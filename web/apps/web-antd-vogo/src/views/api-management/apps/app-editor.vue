<script setup lang="ts">
import type { FormInstance } from 'ant-design-vue';

import type { APIApp, APIAppGrant, APIRegistration } from '#/api/open-api';

import { computed, reactive, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { createAPIAppApi, updateAPIAppApi } from '#/api/open-api';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

import { emptyGrant, grantOf, namesOf } from './app-form';
import GrantFields from './grant-fields.vue';

defineOptions({ name: 'APIAppEditor' });
const props = defineProps<{ record?: APIApp; registrations: APIRegistration[] }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
const t = (key: string) => $t(`api-management.${key}`);
const formRef = ref<FormInstance>();
const saving = ref(false);
const form = reactive({
  contactEmail: '',
  description: '',
  name: '',
  remark: '',
  status: 'active' as 'active' | 'disabled',
});
const grant = ref<APIAppGrant>(emptyGrant());
const editing = computed(() => Boolean(props.record));
const names = computed(() => namesOf(props.record));
const rules = computed(() => ({
  contactEmail: [{ message: t('contactEmailInvalid'), type: 'email' as const, trigger: 'blur' }],
  name: [{ message: t('required'), required: true, trigger: 'blur' }],
}));
watch(open, (visible) => {
  if (!visible) return;
  const record = props.record;
  Object.assign(form, {
    contactEmail: record?.contactEmail ?? '',
    description: record?.description ?? '',
    name: record?.name ?? '',
    remark: record?.remark ?? '',
    status: 'active',
  });
  grant.value = record ? grantOf(record) : emptyGrant();
});
async function save() {
  if (!(await validateEditorForm(formRef.value))) return;
  saving.value = true;
  try {
    const { status, ...fields } = form;
    await (props.record
      ? updateAPIAppApi({ ...fields, ...grant.value, id: props.record.id })
      : createAPIAppApi({ ...fields, ...grant.value, status }));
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
    :title="t(editing ? 'editApp' : 'newApp')"
    :confirm-loading="saving"
    icon="lucide:app-window"
    @ok="save"
  >
    <a-form ref="formRef" scroll-to-first-error :model="form" :rules="rules" layout="vertical">
      <FormSection>
        <a-form-item :label="t('appName')" name="name">
          <a-input v-model:value="form.name" :maxlength="100" />
        </a-form-item>
        <a-form-item :label="t('contactEmail')" name="contactEmail" :extra="t('contactEmailHelp')">
          <a-input v-model:value="form.contactEmail" :maxlength="160" dir="ltr" />
        </a-form-item>
        <a-form-item class="field-wide" :label="t('description')">
          <a-textarea v-model:value="form.description" :maxlength="500" />
        </a-form-item>
        <a-form-item v-if="!editing" :label="t('status')">
          <a-radio-group v-model:value="form.status">
            <a-radio value="active">{{ t('appStates.active') }}</a-radio>
            <a-radio value="disabled">{{ t('appStates.disabled') }}</a-radio>
          </a-radio-group>
        </a-form-item>
      </FormSection>
      <GrantFields
        :value="grant"
        :names="names"
        :registrations="registrations"
        @change="grant = $event"
      />
      <FormSection>
        <a-form-item class="field-wide" :label="t('remark')">
          <a-textarea v-model:value="form.remark" :maxlength="500" />
        </a-form-item>
      </FormSection>
    </a-form>
  </FormDrawer>
</template>
