<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { QrCodeImage } from '@vben/common-ui';
import { preferences } from '@vben/preferences';
import { useUserStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import {
  disableMfaApi,
  enableMfaApi,
  getMfaStatusApi,
  regenerateRecoveryCodesApi,
  setupMfaApi,
  type UserMfaApi,
} from '#/api/system/user-mfa';
import { $t } from '#/locales';

import { groupSecret, MFA_CODE_PATTERN } from './mfa-recovery';
import MfaRecoveryCodes from './mfa-recovery-codes.vue';

const route = useRoute();
const router = useRouter();
const userStore = useUserStore();

const loading = ref(true);
const status = ref<UserMfaApi.Status>();
const setup = ref<UserMfaApi.Setup>();
const enableCode = ref('');
const submitting = ref(false);
const recoveryCodes = ref<string[]>([]);
const recoveryAccount = ref('');

const disableOpen = ref(false);
const disableForm = ref({ code: '', password: '' });
const regenerateOpen = ref(false);
const regenerateCode = ref('');

const showRequiredNotice = computed(
  () => Boolean(status.value?.required) && !status.value?.enabled,
);

async function loadStatus() {
  loading.value = true;
  try {
    status.value = await getMfaStatusApi();
  } finally {
    loading.value = false;
  }
}

function setMfaSetupRequired(required: boolean) {
  if (userStore.userInfo) {
    userStore.setUserInfo({ ...userStore.userInfo, mfaSetupRequired: required });
  }
}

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
    setMfaSetupRequired(false);
    message.success($t('core.mfa.enabledSuccess'));
    await loadStatus();
  } finally {
    enableCode.value = '';
    submitting.value = false;
  }
}

async function finishRecoveryCodes() {
  recoveryCodes.value = [];
  // 被要求绑定而跳到这里的，保存恢复码后回到首页继续使用。
  if (route.query.forceMfa === '1') {
    await router.replace(userStore.userInfo?.homePath || preferences.app.defaultHomePath);
  }
}

async function submitDisable() {
  const { code, password } = disableForm.value;
  if (!password) {
    message.warning($t('core.mfa.passwordRequired'));
    return;
  }
  if (!code.trim()) {
    message.warning($t('core.mfa.codeOrRecoveryRequired'));
    return;
  }
  submitting.value = true;
  try {
    await disableMfaApi({ code: code.trim(), password });
    disableOpen.value = false;
    setMfaSetupRequired(Boolean(status.value?.required));
    message.success($t('core.mfa.disabledSuccess'));
    await loadStatus();
  } finally {
    disableForm.value = { code: '', password: '' };
    submitting.value = false;
  }
}

async function submitRegenerate() {
  const code = regenerateCode.value.trim();
  if (!MFA_CODE_PATTERN.test(code)) {
    message.warning($t('core.mfa.codeRequired'));
    return;
  }
  submitting.value = true;
  try {
    const result = await regenerateRecoveryCodesApi(code);
    regenerateOpen.value = false;
    const info = userStore.userInfo;
    recoveryAccount.value = info ? `${info.username}@${info.tenantId ?? ''}` : '';
    recoveryCodes.value = result.recoveryCodes;
    message.success($t('core.mfa.regenerated'));
    await loadStatus();
  } finally {
    regenerateCode.value = '';
    submitting.value = false;
  }
}

onMounted(loadStatus);
</script>

<template>
  <a-spin :spinning="loading">
    <a-alert
      v-if="showRequiredNotice"
      type="warning"
      show-icon
      class="mb-4"
      data-testid="mfa-required-notice"
      :message="$t('core.mfa.requiredNotice')"
    />
    <a-card :title="$t('core.mfa.title')">
      <p class="text-muted-foreground mb-4">{{ $t('core.mfa.description') }}</p>
      <template v-if="status">
        <a-alert v-if="!status.available" type="info" :message="$t('core.mfa.unavailable')" />
        <MfaRecoveryCodes
          v-else-if="recoveryCodes.length"
          :account="recoveryAccount"
          :codes="recoveryCodes"
          @done="finishRecoveryCodes"
        />
        <template v-else-if="status.enabled">
          <a-descriptions :column="1" class="mb-4" size="small">
            <a-descriptions-item :label="$t('core.mfa.title')">
              <a-tag color="success">{{ $t('core.mfa.statusEnabled') }}</a-tag>
            </a-descriptions-item>
            <a-descriptions-item :label="$t('core.mfa.enabledAt')">
              {{ status.enabledAt || '—' }}
            </a-descriptions-item>
            <a-descriptions-item :label="$t('core.mfa.recoveryRemaining')">
              <span data-testid="mfa-recovery-remaining">
                {{
                  $t('core.mfa.recoveryRemainingValue', { count: status.recoveryCodesRemaining })
                }}
              </span>
            </a-descriptions-item>
          </a-descriptions>
          <a-space>
            <a-button data-testid="mfa-regenerate" @click="regenerateOpen = true">
              {{ $t('core.mfa.regenerate') }}
            </a-button>
            <a-button danger data-testid="mfa-disable" @click="disableOpen = true">
              {{ $t('core.mfa.disable') }}
            </a-button>
          </a-space>
        </template>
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
            <a-button @click="setup = undefined">{{ $t('common.cancel') }}</a-button>
          </a-space>
        </div>
        <template v-else>
          <p class="mb-4">
            <a-tag data-testid="mfa-status">{{ $t('core.mfa.statusDisabled') }}</a-tag>
          </p>
          <a-button
            type="primary"
            :loading="submitting"
            data-testid="mfa-start"
            @click="startSetup"
          >
            {{ $t('core.mfa.start') }}
          </a-button>
        </template>
      </template>
    </a-card>

    <a-modal
      v-model:open="disableOpen"
      :confirm-loading="submitting"
      :title="$t('core.mfa.disable')"
      @ok="submitDisable"
    >
      <p class="mb-3">{{ $t('core.mfa.disableDesc') }}</p>
      <a-alert
        v-if="status?.required"
        type="warning"
        class="mb-3"
        :message="$t('core.mfa.disableRequiredWarning')"
      />
      <a-form layout="vertical">
        <a-form-item :label="$t('core.mfa.passwordPlaceholder')" required>
          <a-input-password v-model:value="disableForm.password" autocomplete="current-password" />
        </a-form-item>
        <a-form-item :label="$t('core.mfa.codeOrRecoveryPlaceholder')" required>
          <a-input v-model:value="disableForm.code" autocomplete="one-time-code" :maxlength="16" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      v-model:open="regenerateOpen"
      :confirm-loading="submitting"
      :title="$t('core.mfa.regenerate')"
      @ok="submitRegenerate"
    >
      <p class="mb-3">{{ $t('core.mfa.regenerateDesc') }}</p>
      <a-input
        v-model:value="regenerateCode"
        autocomplete="one-time-code"
        inputmode="numeric"
        :maxlength="6"
        :placeholder="$t('core.mfa.codePlaceholder')"
      />
    </a-modal>
  </a-spin>
</template>
