<script lang="ts" setup>
import type { FormInstance } from 'ant-design-vue';

import type { VerifyRequest } from '../options';

import type { EncryptionApi } from '#/api/server-center/encryption';

import { reactive, ref, watch } from 'vue';

import { validateEditorForm } from '#/utils/validate-editor-form';

import { t } from '../options';

defineOptions({ name: 'EncryptionVerifyDialog' });

const props = defineProps<{ request?: VerifyRequest }>();
const visible = defineModel<boolean>('open', { default: false });

const PASSWORD_MAX_LENGTH = 128;
const CODE_MAX_LENGTH = 16;

const submitting = ref(false);
const formRef = ref<FormInstance>();
const form = reactive<EncryptionApi.Verification>({ code: '', password: '' });
const resetSigningKey = ref(false);

const passwordRules = [{ message: t('passwordRequired'), required: true }];

watch(visible, (value) => {
  if (!value) return;
  form.password = '';
  form.code = '';
  resetSigningKey.value = false;
});

function close() {
  visible.value = false;
  form.password = '';
  form.code = '';
}

async function handleOk() {
  const request = props.request;
  if (!request || submitting.value) return;
  if (!(await validateEditorForm(formRef.value))) return;
  submitting.value = true;
  try {
    await request.submit({
      code: form.code.trim(),
      password: form.password,
      resetSigningKey: Boolean(request.allowSigningKeyReset && resetSigningKey.value),
    });
    close();
  } catch {
    // 请求层已提示错误（密码不对、动态码不对或后端拒绝），保留输入便于修改后重试。
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <a-modal
    centered
    :confirm-loading="submitting"
    destroy-on-close
    :mask-closable="false"
    :ok-button-props="{ danger: request?.danger }"
    :open="visible"
    :title="request?.title"
    @cancel="close"
    @ok="handleOk"
  >
    <a-alert class="mb-4" :message="request?.notice" show-icon type="warning" />
    <a-form ref="formRef" layout="vertical" :model="form">
      <a-form-item :label="t('password')" name="password" :rules="passwordRules">
        <a-input-password
          v-model:value="form.password"
          autocomplete="current-password"
          data-test="encryption-verify-password"
          :maxlength="PASSWORD_MAX_LENGTH"
        />
      </a-form-item>
      <a-form-item v-if="request?.allowSigningKeyReset" :extra="t('resetSigningKeyHint')">
        <a-checkbox v-model:checked="resetSigningKey" data-test="encryption-reset-signing-key">
          {{ t('resetSigningKey') }}
        </a-checkbox>
      </a-form-item>
      <a-form-item :extra="t('codeHint')" :label="t('code')" name="code">
        <a-input
          v-model:value="form.code"
          autocomplete="one-time-code"
          data-test="encryption-verify-code"
          :maxlength="CODE_MAX_LENGTH"
          :placeholder="t('codePlaceholder')"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
