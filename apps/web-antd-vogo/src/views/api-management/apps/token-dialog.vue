<script setup lang="ts">
import type { FormInstance } from 'ant-design-vue';
import type { Dayjs } from 'dayjs';

import type { APIToken, APITokenGrace } from '#/api/open-api';

import { computed, reactive, ref, watch } from 'vue';

import { createAppTokenApi, rotateAppTokenApi } from '#/api/open-api';
import { $t } from '#/locales';
import { createDatePickerPresets } from '#/utils/date-picker-presets';
import { interfaceNow, parseInterfaceTime } from '#/utils/interface-time';
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: 'APITokenDialog' });
/** rotate 为空时签发新 Token，否则轮换这一把；成功后把明文交给父组件展示一次。 */
const props = defineProps<{ appId: string; rotate?: APIToken }>();
const emit = defineEmits<{ issued: [token: string] }>();
const open = defineModel<boolean>('open', { default: false });
const t = (key: string) => $t(`api-management.${key}`);
const formRef = ref<FormInstance>();
const saving = ref(false);
const form = reactive({ grace: '24h' as APITokenGrace, name: '', remark: '' });
const expiryMode = ref<'at' | 'never'>('never');
const expiry = ref<Dayjs>();
const graceOptions = computed(() =>
  (['none', '1h', '24h', '7d', '30d'] as const).map((value) => ({
    label: t(`graces.${value}`),
    value,
  })),
);
const expiryPresets = computed(() => {
  const now = interfaceNow();
  return createDatePickerPresets(now, $t).filter((preset) => preset.value.isAfter(now));
});
const rules = computed(() => ({
  expiresAt: [
    {
      validator: () => {
        if (expiryMode.value === 'never') return Promise.resolve();
        if (!expiry.value) return Promise.reject(new Error(t('expiryRequired')));
        return expiry.value.isAfter(interfaceNow())
          ? Promise.resolve()
          : Promise.reject(new Error(t('expiryInPast')));
      },
    },
  ],
  name: [{ message: t('required'), required: true, trigger: 'blur' }],
}));
watch(open, (visible) => {
  if (!visible) return;
  const current = props.rotate;
  Object.assign(form, { grace: '24h', name: current?.name ?? '', remark: current?.remark ?? '' });
  const parsed = current?.expiresAt ? parseInterfaceTime(current.expiresAt) : undefined;
  expiry.value = parsed && parsed.isAfter(interfaceNow()) ? parsed : undefined;
  expiryMode.value = expiry.value ? 'at' : 'never';
});
function isPastDay(current: Dayjs) {
  return current.isBefore(interfaceNow(), 'day');
}
async function save() {
  if (!(await validateEditorForm(formRef.value))) return;
  saving.value = true;
  try {
    const expiresAt = expiryMode.value === 'at' ? (expiry.value?.toISOString() ?? '') : '';
    const result = props.rotate
      ? await rotateAppTokenApi({ expiresAt, grace: form.grace, id: props.rotate.id })
      : await createAppTokenApi({
          appId: props.appId,
          expiresAt,
          name: form.name,
          remark: form.remark,
        });
    open.value = false;
    emit('issued', result.token);
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <a-modal
    v-model:open="open"
    centered
    :title="t(rotate ? 'rotateTitle' : 'newToken')"
    :confirm-loading="saving"
    :ok-text="t(rotate ? 'rotate' : 'issue')"
    @ok="save"
  >
    <a-form ref="formRef" :model="form" :rules="rules" layout="vertical">
      <a-alert v-if="rotate" class="mb-4" type="info" show-icon :message="t('rotateHelp')" />
      <a-form-item v-if="!rotate" :label="t('tokenName')" name="name">
        <a-input v-model:value="form.name" :maxlength="100" :placeholder="t('tokenNameHint')" />
      </a-form-item>
      <a-form-item v-if="rotate" :label="t('grace')" :extra="t('graceHelp')">
        <a-select v-model:value="form.grace" :options="graceOptions" />
      </a-form-item>
      <a-form-item :label="t('expiresAt')" name="expiresAt">
        <a-space direction="vertical" class="w-full">
          <a-segmented
            v-model:value="expiryMode"
            :options="[
              { label: t('neverExpires'), value: 'never' },
              { label: t('expiresAtTime'), value: 'at' },
            ]"
          />
          <a-date-picker
            v-if="expiryMode === 'at'"
            v-model:value="expiry"
            :disabled-date="isPastDay"
            :presets="expiryPresets"
            show-time
            format="YYYY-MM-DD HH:mm:ss"
            class="w-full"
          />
        </a-space>
      </a-form-item>
      <a-form-item v-if="!rotate" :label="t('remark')">
        <a-textarea v-model:value="form.remark" :maxlength="500" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
