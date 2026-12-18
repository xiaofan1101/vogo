<script setup lang="ts">
import type { UserMfaApi } from '#/api/system/user-mfa';

import { computed, nextTick, onMounted, ref } from 'vue';

import { QrCodeImage } from '@vben/common-ui';

import { message } from 'ant-design-vue';

import { enableMfaApi, setupMfaApi } from '#/api/system/user-mfa';
import { $t } from '#/locales';
import { MFA_CODE_PATTERN } from '#/utils/mfa';

import { groupSecret } from './mfa-recovery';
import MfaRecoveryCodes from './mfa-recovery-codes.vue';

interface Props {
  /** 一打开就生成密钥（首次登录被要求绑定时），否则先显示「开启二次验证」按钮 */
  autoStart?: boolean;
  /** 允许取消正在进行的绑定（个人中心可以取消，首次登录被要求时不能跳过） */
  cancellable?: boolean;
}

/**
 * 绑定验证器分三步，每步一屏：扫描二维码 → 输入动态码确认 → 保存恢复码。个人中心和首次登录的账号安全设置共用。
 * 确认开启后发出 enabled，看完恢复码后发出 done。
 */
type Stage = 'idle' | 'recovery' | 'scan' | 'verify';

const props = withDefaults(defineProps<Props>(), { autoStart: false, cancellable: true });
const emit = defineEmits<{ done: []; enabled: [] }>();

const stage = ref<Stage>('idle');
const setup = ref<UserMfaApi.Setup>();
const enableCode = ref('');
const submitting = ref(false);
const recoveryCodes = ref<string[]>([]);
const recoveryAccount = ref('');
const codeInput = ref<{ focus: () => void }>();

const stepIndex = computed(() => ({ idle: 0, recovery: 2, scan: 0, verify: 1 })[stage.value]);
const steps = computed(() => [
  { title: $t('core.mfa.stepScan') },
  { title: $t('core.mfa.stepVerify') },
  { title: $t('core.mfa.stepRecovery') },
]);

async function startSetup() {
  submitting.value = true;
  try {
    setup.value = await setupMfaApi();
    enableCode.value = '';
    stage.value = 'scan';
  } finally {
    submitting.value = false;
  }
}

/** 进入输入动态码这一步，并把焦点放到输入框上，可以直接输入。 */
async function goToVerify() {
  stage.value = 'verify';
  await nextTick();
  codeInput.value?.focus();
}

function cancelSetup() {
  setup.value = undefined;
  enableCode.value = '';
  stage.value = 'idle';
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
    stage.value = 'recovery';
    message.success($t('core.mfa.enabledSuccess'));
    emit('enabled');
  } finally {
    enableCode.value = '';
    submitting.value = false;
  }
}

function finish() {
  recoveryCodes.value = [];
  stage.value = 'idle';
  emit('done');
}

onMounted(() => {
  if (props.autoStart) void startSetup();
});
</script>

<template>
  <template v-if="stage === 'idle'">
    <a-spin v-if="props.autoStart && submitting" class="w-full" />
    <template v-else>
      <p v-if="!props.autoStart" class="mb-4">
        <a-tag data-testid="mfa-status">{{ $t('core.mfa.statusDisabled') }}</a-tag>
      </p>
      <a-button type="primary" :loading="submitting" data-testid="mfa-start" @click="startSetup">
        {{ $t('core.mfa.start') }}
      </a-button>
    </template>
  </template>

  <div v-else class="max-w-xl" data-testid="mfa-setup">
    <a-steps :current="stepIndex" :items="steps" class="mb-6" size="small" />

    <div v-if="stage === 'scan' && setup" data-testid="mfa-step-scan">
      <p class="mb-3">{{ $t('core.mfa.scanHint') }}</p>
      <QrCodeImage :value="setup.otpauthUri" :alt="setup.issuer" :size="180" />
      <p class="mb-1 mt-4 text-sm text-muted-foreground">{{ $t('core.mfa.manualHint') }}</p>
      <div class="mb-6 flex flex-wrap items-center gap-2">
        <code class="rounded border px-2 py-1 font-mono" data-testid="mfa-secret">
          {{ groupSecret(setup.secret) }}
        </code>
        <a-button size="small" @click="copySecret">{{ $t('core.mfa.copySecret') }}</a-button>
      </div>
      <a-space>
        <a-button type="primary" data-testid="mfa-next" @click="goToVerify">
          {{ $t('core.mfa.next') }}
        </a-button>
        <a-button v-if="props.cancellable" @click="cancelSetup">{{ $t('common.cancel') }}</a-button>
      </a-space>
    </div>

    <div v-else-if="stage === 'verify'" data-testid="mfa-step-verify">
      <p class="mb-3">{{ $t('core.mfa.verifyHint') }}</p>
      <a-input
        ref="codeInput"
        v-model:value="enableCode"
        autocomplete="one-time-code"
        class="mb-6 max-w-60"
        inputmode="numeric"
        :maxlength="6"
        :placeholder="$t('core.mfa.codePlaceholder')"
        data-testid="mfa-enable-code"
        @press-enter="confirmEnable"
      />
      <div>
        <a-space>
          <a-button data-testid="mfa-back" @click="stage = 'scan'">
            {{ $t('core.mfa.back') }}
          </a-button>
          <a-button
            type="primary"
            :loading="submitting"
            data-testid="mfa-confirm-enable"
            @click="confirmEnable"
          >
            {{ $t('core.mfa.confirmEnable') }}
          </a-button>
          <a-button v-if="props.cancellable" @click="cancelSetup">
            {{ $t('common.cancel') }}
          </a-button>
        </a-space>
      </div>
    </div>

    <MfaRecoveryCodes
      v-else-if="stage === 'recovery'"
      :account="recoveryAccount"
      :codes="recoveryCodes"
      @done="finish"
    />
  </div>
</template>
