<script lang="ts" setup>
import type { UserApi } from '#/api/system/user';

import { ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { resetUserPasswordApi } from '#/api/system/user';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';
import { StepUpInterrupted } from '#/utils/response-error-code';

defineOptions({ name: 'UserResetPasswordDialog' });

const props = defineProps<{ record?: UserApi.Item }>();
const open = defineModel<boolean>('open', { default: false });

const { modalProps, submit, submitting } = useModalSubmit(
  open,
  handleResetPasswordSubmit,
  () => props.record?.id,
);
const resetPassword = ref('');

watch(open, () => {
  resetPassword.value = '';
});

async function handleResetPasswordSubmit(close: () => void) {
  if (!props.record || !resetPassword.value) {
    message.warning($t('system.texts.enterANewPassword'));
    return;
  }
  try {
    await resetUserPasswordApi([props.record.id], resetPassword.value);
    message.success($t('system.texts.passwordResetSuccessfully'));
    close();
  } catch (error) {
    // 二次验证被取消时保留弹窗和输入，其他错误交给请求层提示。
    if (!(error instanceof StepUpInterrupted)) throw error;
  }
}
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    v-bind="modalProps"
    :title="$t('system.texts.resetPassword')"
    @ok="submit"
  >
    <a-form :disabled="submitting" layout="vertical">
      <a-form-item :label="$t('system.texts.userArg0', { arg0: record?.username || '' })">
        <a-input-password
          v-model:value="resetPassword"
          autocomplete="new-password"
          :placeholder="$t('system.texts.enterANewPasswordThatMeetsTheCurrentSecurityPolicy')"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
