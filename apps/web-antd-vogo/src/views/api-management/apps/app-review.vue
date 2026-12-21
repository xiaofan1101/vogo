<script setup lang="ts">
import type { APIApp, APIAppGrant, APIDeveloper, APIRegistration } from '#/api/open-api';

import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { getAPIAppDetailApi, reviewAPIAppApi } from '#/api/open-api';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';

import { grantOf, namesOf } from './app-form';
import GrantFields from './grant-fields.vue';

defineOptions({ name: 'APIAppReview' });
const props = defineProps<{ record?: APIApp; registrations: APIRegistration[] }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
const t = (key: string) => $t(`api-management.${key}`);
const saving = ref(false);
const approve = ref(true);
const reviewRemark = ref('');
const grant = ref<APIAppGrant>();
const developer = ref<APIDeveloper | null>(null);
let openCount = 0;
// 批准的接口只能从申请的和已有的接口里选；默认勾上申请的全部。
const choices = computed(() => {
  const record = props.record;
  return record ? [...new Set([...record.apiCodes, ...record.pendingApiCodes])] : [];
});
const apiName = (code: string) =>
  props.registrations.find((api) => api.code === code)?.name || code;
watch(open, async (visible) => {
  if (!visible || !props.record) return;
  const current = ++openCount;
  const record = props.record;
  approve.value = true;
  reviewRemark.value = '';
  grant.value = { ...grantOf(record), apiCodes: [...choices.value] };
  developer.value = null;
  const detail = await getAPIAppDetailApi(record.id);
  if (current === openCount) developer.value = detail.developer;
});
async function save() {
  if (!props.record || !grant.value) return;
  if (!approve.value && !reviewRemark.value.trim()) {
    message.warning(t('reviewRemarkRequired'));
    return;
  }
  saving.value = true;
  try {
    await reviewAPIAppApi({
      ...grant.value,
      approve: approve.value,
      id: props.record.id,
      reviewRemark: reviewRemark.value,
    });
    message.success(t('saved'));
    open.value = false;
    emit('success');
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <FormDrawer
    v-model:open="open"
    :title="t('reviewTitle')"
    :confirm-loading="saving"
    :ok-text="t(approve ? 'approve' : 'reject')"
    icon="lucide:clipboard-check"
    @ok="save"
  >
    <a-form v-if="record && grant" layout="vertical">
      <FormSection :title="t('request')" icon="lucide:inbox">
        <a-descriptions :column="1" size="small" bordered class="field-wide">
          <a-descriptions-item :label="t('appName')">{{ record.name }}</a-descriptions-item>
          <a-descriptions-item :label="t('developer')">{{
            developer?.displayName || record.developerName
          }}</a-descriptions-item>
          <a-descriptions-item :label="t('contactEmail')">
            <span dir="ltr">{{ developer?.contactEmail || '—' }}</span>
          </a-descriptions-item>
          <a-descriptions-item :label="t('description')">{{
            record.description || '—'
          }}</a-descriptions-item>
          <a-descriptions-item :label="t('requestedAPIs')">
            {{ record.pendingApiCodes.map(apiName).join(', ') }}
          </a-descriptions-item>
          <a-descriptions-item :label="t('requestReason')">{{
            record.pendingReason || '—'
          }}</a-descriptions-item>
        </a-descriptions>
        <a-form-item class="field-wide" :label="t('reviewDecision')">
          <a-radio-group v-model:value="approve">
            <a-radio-button :value="true">{{ t('approve') }}</a-radio-button>
            <a-radio-button :value="false">{{ t('reject') }}</a-radio-button>
          </a-radio-group>
        </a-form-item>
        <a-form-item class="field-wide" :label="t('reviewRemark')" :required="!approve">
          <a-textarea
            v-model:value="reviewRemark"
            :maxlength="500"
            :placeholder="t('reviewRemarkHint')"
          />
        </a-form-item>
      </FormSection>
      <GrantFields
        v-if="approve"
        :value="grant"
        :names="namesOf(record)"
        :codes="choices"
        :registrations="registrations"
        @change="grant = $event"
      />
    </a-form>
  </FormDrawer>
</template>
