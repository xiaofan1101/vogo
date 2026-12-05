<script lang="ts" setup>
import { ref } from 'vue';

import { ApiError } from '../api';
import { authError, authCopy as t } from '../auth-copy';
import { MFA_TICKET_INVALID, verifyMfaApi } from '../member-auth';

defineOptions({ name: 'MemberMfaVerify' });

// 登录第二步，密码、短信、第三方和扫码登录共用：凭第一步的票据加动态码或恢复码换取会员令牌。
const props = defineProps<{ ticket: string }>();
const emit = defineEmits<{
  /** 会员放弃这次登录，回到第一步。 */
  cancel: [];
  /** 票据失效（过期、试错 5 次或账号状态变了），要回到第一步重新登录。 */
  expired: [];
  /** 验证通过：会员令牌，以及这次登录是否恢复了本人注销的账号。 */
  verified: [accessToken: string, restored: boolean];
}>();

/** 恢复码 8 个字符加连字符，动态码 6 位，与服务端的长度上限一致。 */
const CODE_MAX_LENGTH = 16;

const code = ref('');
const busy = ref(false);
const message = ref('');

function isTicketInvalid(error: unknown): boolean {
  return error instanceof ApiError && error.reason === MFA_TICKET_INVALID;
}

async function submit() {
  const value = code.value.trim();
  if (busy.value || !value) return;
  busy.value = true;
  message.value = '';
  try {
    const result = await verifyMfaApi(props.ticket, value);
    if (!result.accessToken) throw new Error(t.failed);
    emit('verified', result.accessToken, !!result.restored);
  } catch (error) {
    if (isTicketInvalid(error)) {
      emit('expired');
      return;
    }
    // 动态码错误、限流或服务暂不可用：留在这一步，可以重试。
    message.value = authError(error);
  } finally {
    // 动态码和恢复码只用于这一次请求，不留在页面状态里。
    code.value = '';
    busy.value = false;
  }
}
</script>

<template>
  <section class="auth-box mfa-verify" :aria-busy="busy">
    <h3>{{ t.mfaVerifyTitle }}</h3>
    <p>{{ t.mfaVerifyHint }}</p>
    <p class="mfa-verify-tip">{{ t.mfaVerifyTip }}</p>
    <p v-if="message" class="mfa-verify-error" role="alert">{{ message }}</p>
    <form @submit.prevent="submit">
      <input
        v-model="code"
        autocomplete="one-time-code"
        :aria-label="t.mfaCodeOrRecovery"
        :maxlength="CODE_MAX_LENGTH"
        :placeholder="t.mfaCodeOrRecovery"
        required
      />
      <button class="primary-btn full" :disabled="busy || !code.trim()" type="submit">
        {{ t.mfaVerifySubmit }}
      </button>
    </form>
    <button class="secondary-btn full" :disabled="busy" type="button" @click="emit('cancel')">
      {{ t.mfaBackToLogin }}
    </button>
  </section>
</template>

<style scoped>
.mfa-verify h3 {
  margin: 0 0 12px;
}

.mfa-verify-tip {
  font-size: 13px;
  color: var(--text-muted);
}

.mfa-verify-error {
  color: var(--danger);
}

.mfa-verify .secondary-btn {
  margin-top: 10px;
}
</style>
