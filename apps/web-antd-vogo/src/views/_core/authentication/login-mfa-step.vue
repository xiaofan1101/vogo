<script setup lang="ts">
import { computed, ref } from 'vue';

import { $t } from '@vben/locales';

import { message } from 'ant-design-vue';

interface Props {
  loading?: boolean;
}

defineOptions({ name: 'LoginMfaStep' });

withDefaults(defineProps<Props>(), { loading: false });

const emit = defineEmits<{ back: []; submit: [code: string] }>();

const code = ref('');
const useRecovery = ref(false);

const placeholder = computed(() =>
  useRecovery.value ? $t('core.login.mfaRecoveryPlaceholder') : $t('core.login.mfaCodePlaceholder'),
);

function submit() {
  const value = code.value.trim();
  if (!value) {
    message.warning($t('core.login.mfaCodeRequired'));
    return;
  }
  emit('submit', value);
}

function toggleRecovery() {
  useRecovery.value = !useRecovery.value;
  code.value = '';
}

/** 提交失败后清空输入，动态码或恢复码不留在页面上。 */
function clear() {
  code.value = '';
}

defineExpose({ clear });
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
      :loading="loading"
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
