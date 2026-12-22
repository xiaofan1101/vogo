<script setup lang="ts">
import type { MemberApi } from '#/api/member/member';

import { ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { resetMemberPasswordApi } from '#/api/member/member';
import { $t } from '#/locales';

defineOptions({ name: 'MemberPasswordDialog' });
const props = defineProps<{ record?: MemberApi.MemberItem }>();
const resetOpen = defineModel<boolean>('open', { default: false });

const resetting = ref(false);

const resetPassword = ref('');

const resetTarget = ref<MemberApi.MemberItem>();

watch(resetOpen, (value) => {
  if (!value) return;
  resetTarget.value = props.record;
  resetPassword.value = '';
});

async function handleResetPasswordSubmit() {
  if (!resetTarget.value || !resetPassword.value) {
    message.warning($t('member.list.validateNewPassword'));
    return;
  }
  resetting.value = true;
  try {
    await resetMemberPasswordApi(resetTarget.value.id, resetPassword.value);
    message.success($t('member.list.passwordResetSuccess'));
    resetOpen.value = false;
  } finally {
    resetting.value = false;
  }
}
</script>
<template>
  <a-modal
    centered
    v-model:open="resetOpen"
    :confirm-loading="resetting"
    :title="$t('member.list.resetPassword')"
    @ok="handleResetPasswordSubmit"
  >
    <a-form layout="vertical">
      <a-form-item
        :label="$t('member.list.resetPasswordLabel', { name: resetTarget?.username || '' })"
      >
        <a-input-password
          v-model:value="resetPassword"
          autocomplete="new-password"
          :placeholder="$t('member.list.validateNewPassword')"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
