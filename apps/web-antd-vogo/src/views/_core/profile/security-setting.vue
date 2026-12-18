<script setup lang="ts">
import type { UserMfaApi } from '#/api/system/user-mfa';

import { computed, onMounted, ref } from 'vue';

import { useUserStore } from '@vben/stores';
import { formatDateTime } from '@vben/utils';

import { message } from 'ant-design-vue';

import { verifyContactApi } from '#/api/account-security';
import { disableMfaApi, getMfaStatusApi, regenerateRecoveryCodesApi } from '#/api/system/user-mfa';
import { $t } from '#/locales';
import { MFA_CODE_PATTERN } from '#/utils/mfa';

import MfaRecoveryCodes from './mfa-recovery-codes.vue';
import MfaSetupFlow from './mfa-setup-flow.vue';

const contact = ref<{ channel: 'email' | 'sms'; code: string; password: string }>();
async function confirmContact() {
  const input = contact.value;
  if (!input || !input.password || !MFA_CODE_PATTERN.test(input.code) || submitting.value) return;
  submitting.value = true;
  try {
    await verifyContactApi({ ...input });
    contact.value = undefined;
    message.success($t('system.texts.operationSuccessful'));
  } finally {
    input.password = '';
    submitting.value = false;
  }
}
const userStore = useUserStore();
const needsLocalPassword = computed(() => userStore.userInfo?.localPassword !== false);

const loading = ref(true);
const status = ref<UserMfaApi.Status>();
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

// 绑定确认后账号不再需要强制绑定；恢复码看完后再刷新状态，否则状态一变就看不到恢复码了。
function onMfaEnabled() {
  setMfaSetupRequired(false);
}

async function finishRecoveryCodes() {
  recoveryCodes.value = [];
  await loadStatus();
}

async function submitDisable() {
  const { code, password } = disableForm.value;
  if (needsLocalPassword.value && !password) {
    message.warning($t('core.mfa.passwordRequired'));
    return;
  }
  if (!code.trim()) {
    message.warning($t('core.mfa.codeOrRecoveryRequired'));
    return;
  }
  submitting.value = true;
  try {
    await disableMfaApi({ code: code.trim(), ...(needsLocalPassword.value ? { password } : {}) });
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
    <section v-if="!showRequiredNotice && userStore.userInfo?.localPassword" class="mb-6">
      <h2 class="mb-2 text-base font-semibold">{{ $t('security.verify') }}</h2>
      <a-space wrap>
        <a-button
          v-for="kind in ['email', 'sms'] as const"
          :key="kind"
          @click="contact = { channel: kind, code: '', password: '' }"
          >{{ $t(kind === 'email' ? 'security.verify-email' : 'security.verify-phone') }}</a-button
        >
      </a-space>
      <a-modal
        v-if="contact"
        centered
        open
        :title="$t('security.verify')"
        :confirm-loading="submitting"
        :ok-button-props="{ disabled: !contact.password || contact.code.length !== 6 }"
        @cancel="contact = undefined"
        @ok="confirmContact"
      >
        <a-form layout="vertical">
          <a-form-item :label="$t('core.forgetPassword.code')" required>
            <a-input
              v-model:value="contact.code"
              autocomplete="one-time-code"
              :maxlength="6"
              inputmode="numeric"
            />
          </a-form-item>
          <a-form-item :label="$t('core.mfa.passwordPlaceholder')" required
            ><a-input-password
              v-model:value="contact.password"
              autocomplete="current-password"
              :maxlength="128"
          /></a-form-item>
        </a-form>
      </a-modal>
    </section>
    <section>
      <h2 class="mb-1 text-base font-semibold">{{ $t('core.mfa.title') }}</h2>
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
              {{ status.enabledAt ? formatDateTime(status.enabledAt) : '—' }}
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
            <a-button
              v-if="!status.required"
              danger
              data-testid="mfa-disable"
              @click="disableOpen = true"
            >
              {{ $t('core.mfa.disable') }}
            </a-button>
          </a-space>
        </template>
        <MfaSetupFlow v-else @done="finishRecoveryCodes" @enabled="onMfaEnabled" />
      </template>
    </section>

    <a-modal
      centered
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
        <a-form-item v-if="needsLocalPassword" :label="$t('core.mfa.passwordPlaceholder')" required>
          <a-input-password v-model:value="disableForm.password" autocomplete="current-password" />
        </a-form-item>
        <a-form-item :label="$t('core.mfa.codeOrRecoveryPlaceholder')" required>
          <a-input v-model:value="disableForm.code" autocomplete="one-time-code" :maxlength="16" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      centered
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
