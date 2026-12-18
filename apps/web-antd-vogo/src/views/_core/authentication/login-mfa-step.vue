<script setup lang="ts">
import { computed, ref } from 'vue';

import { $t } from '@vben/locales';

import { message } from 'ant-design-vue';

import { useAuthStore } from '#/store';
import { responseErrorCode } from '#/utils/response-error-code';

import { MFA_TICKET_INVALID_CODE } from './login-captcha';

defineOptions({ name: 'LoginMfaStep' });

const props = defineProps<{ ticket: string }>();
const emit = defineEmits<{ back: []; success: [] }>();
const auth = useAuthStore();

const code = ref('');
const useRecovery = ref(false);

const placeholder = computed(() =>
  useRecovery.value ? $t('core.login.mfaRecoveryPlaceholder') : $t('core.login.mfaCodePlaceholder'),
);

async function submit() {
  if (auth.loginLoading) return;
  const value = code.value.trim();
  if (!value) {
    message.warning($t('core.login.mfaCodeRequired'));
    return;
  }
  try {
    await auth.authVerifyMfa({ code: value, ticket: props.ticket });
    emit('success');
  } catch (error) {
    // 票据过期或次数用完时回到第一步，其他错误允许继续输入。
    if (responseErrorCode(error) === MFA_TICKET_INVALID_CODE) emit('back');
  } finally {
    code.value = '';
  }
}

function toggleRecovery() {
  useRecovery.value = !useRecovery.value;
  code.value = '';
}
</script>

<template>
  <div data-testid="login-mfa-step">
    <h2 class="mb-2 text-2xl font-bold">{{ $t('core.login.mfaTitle') }}</h2>
    <p class="text-muted-foreground mb-6 text-sm">
      {{ useRecovery ? $t('core.login.mfaRecoveryDesc') : $t('core.login.mfaDesc') }}
    </p>
    <a-input
      v-model:value="code"
      autocomplete="one-time-code"
      size="large"
      :inputmode="useRecovery ? 'text' : 'numeric'"
      :maxlength="useRecovery ? 16 : 6"
      :placeholder="placeholder"
      data-testid="mfa-code"
      @press-enter="submit"
    />
    <a-button
      block
      class="mt-4"
      size="large"
      type="primary"
      :loading="auth.loginLoading"
      data-testid="mfa-submit"
      @click="submit"
    >
      {{ $t('core.login.mfaVerify') }}
    </a-button>
    <div class="mt-4 flex justify-between text-sm">
      <a class="vben-link" data-testid="mfa-toggle-recovery" @click="toggleRecovery">
        {{ useRecovery ? $t('core.login.mfaUseTotp') : $t('core.login.mfaUseRecovery') }}
      </a>
      <a class="vben-link" data-testid="mfa-back" @click="emit('back')">
        {{ $t('core.login.mfaBack') }}
      </a>
    </div>
  </div>
</template>
