<script setup lang="ts">
import { onMounted, ref } from 'vue';

import { QrCodeImage } from '@vben/common-ui';

import { message } from 'ant-design-vue';

import { enableMfaApi, setupMfaApi, type UserMfaApi } from '#/api/system/user-mfa';
import { $t } from '#/locales';

import { groupSecret, MFA_CODE_PATTERN } from './mfa-recovery';
import MfaRecoveryCodes from './mfa-recovery-codes.vue';

interface Props {
  /** 一打开就生成密钥（首次登录被要求绑定时），否则先显示「开始绑定」按钮 */
  autoStart?: boolean;
  /** 允许取消正在进行的绑定（个人中心可以取消，首次登录被要求时不能跳过） */
  cancellable?: boolean;
}

const props = withDefaults(defineProps<Props>(), { autoStart: false, cancellable: true });
const emit = defineEmits<{ done: []; enabled: [] }>();

const setup = ref<UserMfaApi.Setup>();
const enableCode = ref('');
const submitting = ref(false);
const recoveryCodes = ref<string[]>([]);
const recoveryAccount = ref('');

async function startSetup() {
  submitting.value = true;
  try {
    setup.value = await setupMfaApi();
    enableCode.value = '';
  } finally {
    submitting.value = false;
  }
}

async function copySecret() {
  try {
    await navigator.clipboard.writeText(setup.value?.secret ?? '');
    message.success($t('core.mfa.copied'));
  } catch {
    message.error($t('core.mfa.copyFailed'));
  }
}

async function confirmEnable() {
  const code = enableCode.value.trim();
  if (!MFA_CODE_PATTERN.test(code)) {
    message.warning($t('core.mfa.codeRequired'));
    return;
  }
  submitting.value = true;
  try {
    const result = await enableMfaApi(code);
    recoveryAccount.value = setup.value?.account ?? '';
    recoveryCodes.value = result.recoveryCodes;
    setup.value = undefined;
    message.success($t('core.mfa.enabledSuccess'));
    emit('enabled');
  } finally {
    enableCode.value = '';
    submitting.value = false;
  }
}

function finish() {
  recoveryCodes.value = [];
  emit('done');
}

onMounted(() => {
  if (props.autoStart) void startSetup();
});
</script>

<template>
  <MfaRecoveryCodes
    v-if="recoveryCodes.length"
    :account="recoveryAccount"
    :codes="recoveryCodes"
    @done="finish"
  />
  <div v-else-if="setup" data-testid="mfa-setup">
    <h4 class="mb-2 font-medium">{{ $t('core.mfa.scanTitle') }}</h4>
    <QrCodeImage :value="setup.otpauthUri" :alt="setup.issuer" :size="180" />
    <p class="mb-1 mt-3 text-sm">{{ $t('core.mfa.manualHint') }}</p>
    <a-space class="mb-4">
      <code class="rounded border px-2 py-1 font-mono" data-testid="mfa-secret">
        {{ groupSecret(setup.secret) }}
      </code>
      <a-button size="small" @click="copySecret">{{ $t('core.mfa.copySecret') }}</a-button>
    </a-space>
    <h4 class="mb-2 font-medium">{{ $t('core.mfa.confirmTitle') }}</h4>
    <a-space>
      <a-input
        v-model:value="enableCode"
        autocomplete="one-time-code"
        inputmode="numeric"
        :maxlength="6"
        :placeholder="$t('core.mfa.codePlaceholder')"
        data-testid="mfa-enable-code"
        @press-enter="confirmEnable"
      />
      <a-button
        type="primary"
        :loading="submitting"
        data-testid="mfa-confirm-enable"
        @click="confirmEnable"
      >
        {{ $t('core.mfa.confirmEnable') }}
      </a-button>
      <a-button v-if="props.cancellable" @click="setup = undefined">
        {{ $t('common.cancel') }}
      </a-button>
    </a-space>
  </div>
  <template v-else>
    <p class="mb-4">
      <a-tag data-testid="mfa-status">{{ $t('core.mfa.statusDisabled') }}</a-tag>
    </p>
    <a-button type="primary" :loading="submitting" data-testid="mfa-start" @click="startSetup">
      {{ $t('core.mfa.start') }}
    </a-button>
  </template>
</template>
