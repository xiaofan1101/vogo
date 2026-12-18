<script lang="ts" setup>
import type { MfaSetup, MfaStatus } from '../member-auth';

import { computed, onMounted, ref } from 'vue';

import QRCode from 'qrcode';

import { ApiError } from '../api';
import { authError, authCopy as t } from '../auth-copy';
import { interpolate } from '../copy';
import {
  disableMfaApi,
  enableMfaApi,
  getMfaStatusApi,
  regenerateRecoveryCodesApi,
  setupMfaApi,
} from '../member-auth';

defineOptions({ name: 'MemberMfaSettings' });

const emit = defineEmits<{
  /** 已关闭二次验证：服务端让本人所有会话失效，要按会话失效处理。 */
  mfaDisabled: [];
  saved: [];
}>();

/** 动态码是 6 位数字；恢复码 8 个字符加连字符，输入上限与服务端一致。 */
const TOTP_LENGTH = 6;
const TOTP_PATTERN = '[0-9]{6}';
const CODE_MAX_LENGTH = 16;
const QR_SIZE = 200;
/** 密钥每 4 个字符一组显示，便于手动输入；复制时用原始密钥。 */
const SECRET_GROUP = /.{1,4}/g;
/** 这些错误说明页面上的状态已过时（如在别处开启或关闭过）：重新读取状态，回到对应入口。 */
const STALE_STATE_ERRORS = new Set([
  'member_auth.mfa_already_enabled',
  'member_auth.mfa_not_enabled',
  'member_auth.mfa_setup_required',
]);

type MfaAction = 'disable' | 'regenerate';

const status = ref<MfaStatus>();
const setup = ref<MfaSetup>();
const qrImage = ref('');
// 恢复码明文只在开启或重新生成后显示这一次，离开页面即丢弃。
const recoveryCodes = ref<string[]>([]);
const action = ref<MfaAction>();
const code = ref('');
const busy = ref(false);
const message = ref('');
const groupedSecret = computed(() => setup.value?.secret.match(SECRET_GROUP)?.join(' ') ?? '');

async function loadStatus() {
  status.value = await getMfaStatusApi();
}

function resetForms() {
  setup.value = undefined;
  qrImage.value = '';
  action.value = undefined;
  code.value = '';
}

async function recover(error: unknown) {
  message.value = authError(error);
  if (!(error instanceof ApiError && STALE_STATE_ERRORS.has(error.reason ?? ''))) return;
  resetForms();
  try {
    await loadStatus();
  } catch (reloadError) {
    message.value = authError(reloadError);
  }
}

async function run(work: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  message.value = '';
  try {
    await work();
  } catch (error) {
    await recover(error);
  } finally {
    // 动态码和恢复码只用于这一次请求，不留在页面状态里。
    code.value = '';
    busy.value = false;
  }
}

function startSetup() {
  return run(async () => {
    const result = await setupMfaApi();
    setup.value = result;
    qrImage.value = await QRCode.toDataURL(result.otpauthUri, { margin: 2, width: QR_SIZE });
  });
}

function confirmEnable() {
  return run(async () => {
    const result = await enableMfaApi(code.value.trim());
    resetForms();
    recoveryCodes.value = result.recoveryCodes;
    message.value = t.mfaEnabledDone;
    await loadStatus();
  });
}

function confirmRegenerate() {
  return run(async () => {
    const result = await regenerateRecoveryCodesApi(code.value.trim());
    resetForms();
    recoveryCodes.value = result.recoveryCodes;
    message.value = t.mfaRegenerated;
    await loadStatus();
  });
}

function confirmDisable() {
  return run(async () => {
    await disableMfaApi(code.value.trim());
    resetForms();
    emit('mfaDisabled');
  });
}

function chooseAction(next?: MfaAction) {
  action.value = next;
  code.value = '';
  message.value = '';
}

function cancelSetup() {
  resetForms();
  message.value = '';
}

function finishRecoveryCodes() {
  emit('saved');
  recoveryCodes.value = [];
  message.value = '';
}

async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text);
    message.value = t.mfaCopied;
  } catch {
    message.value = t.mfaCopyFailed;
  }
}

onMounted(() => run(loadStatus));
</script>

<template>
  <div class="mfa-settings" :aria-busy="busy">
    <h4>
      {{ t.mfaTitle }}
      <span v-if="status" class="mfa-tag" :class="{ on: status.enabled }">
        {{ status.enabled ? t.mfaOn : t.mfaOff }}
      </span>
    </h4>
    <p>{{ t.mfaIntro }}</p>
    <p class="mfa-muted">{{ t.mfaLostHint }}</p>
    <p v-if="message" aria-live="polite" role="status">{{ message }}</p>
    <div v-if="recoveryCodes.length" class="mfa-recovery">
      <h5>{{ t.mfaRecoveryTitle }}</h5>
      <p class="mfa-warning">{{ t.mfaRecoveryOnce }}</p>
      <ul>
        <li v-for="item in recoveryCodes" :key="item">{{ item }}</li>
      </ul>
      <button type="button" @click="copyText(recoveryCodes.join('\n'))">
        {{ t.mfaCopyCodes }}
      </button>
      <button type="button" @click="finishRecoveryCodes">{{ t.mfaSavedCodes }}</button>
    </div>
    <template v-else-if="status?.enabled">
      <p>{{ interpolate(t.mfaRecoveryLeft, { count: status.recoveryCodesLeft }) }}</p>
      <div v-if="!action">
        <button :disabled="busy" type="button" @click="chooseAction('regenerate')">
          {{ t.mfaRegenerate }}
        </button>
        <button
          v-if="!status.required"
          class="danger"
          :disabled="busy"
          type="button"
          @click="chooseAction('disable')"
        >
          {{ t.mfaDisable }}
        </button>
      </div>
      <form
        v-else-if="action === 'regenerate'"
        class="mfa-regenerate"
        @submit.prevent="confirmRegenerate"
      >
        <p>{{ t.mfaRegenerateHint }}</p>
        <label>
          {{ t.mfaTotp }}
          <input
            v-model="code"
            autocomplete="one-time-code"
            inputmode="numeric"
            :maxlength="TOTP_LENGTH"
            :pattern="TOTP_PATTERN"
            required
          />
        </label>
        <p class="mfa-muted">{{ t.mfaAttemptsTip }}</p>
        <button :disabled="busy">{{ t.mfaRegenerate }}</button>
        <button :disabled="busy" type="button" @click="chooseAction()">{{ t.cancel }}</button>
      </form>
      <form v-else class="mfa-disable" @submit.prevent="confirmDisable">
        <p>{{ t.mfaDisableHint }}</p>
        <label>
          {{ t.mfaCodeOrRecovery }}
          <input
            v-model="code"
            autocomplete="one-time-code"
            :maxlength="CODE_MAX_LENGTH"
            required
          />
        </label>
        <p class="mfa-muted">{{ t.mfaAttemptsTip }}</p>
        <button class="danger" :disabled="busy">{{ t.mfaDisable }}</button>
        <button :disabled="busy" type="button" @click="chooseAction()">{{ t.cancel }}</button>
      </form>
    </template>
    <form v-else-if="setup" class="mfa-setup" @submit.prevent="confirmEnable">
      <p>{{ t.mfaScanHint }}</p>
      <img v-if="qrImage" :alt="t.mfaQrAlt" :height="QR_SIZE" :src="qrImage" :width="QR_SIZE" />
      <dl>
        <dt>{{ t.mfaAccount }}</dt>
        <dd>{{ setup.issuer }} · {{ setup.account }}</dd>
        <dt>{{ t.mfaSecret }}</dt>
        <dd>
          <code class="mfa-secret">{{ groupedSecret }}</code>
          <button type="button" @click="copyText(setup.secret)">{{ t.mfaCopySecret }}</button>
        </dd>
      </dl>
      <label>
        {{ t.mfaTotp }}
        <input
          v-model="code"
          autocomplete="one-time-code"
          inputmode="numeric"
          :maxlength="TOTP_LENGTH"
          :pattern="TOTP_PATTERN"
          required
        />
      </label>
      <p class="mfa-muted">{{ t.mfaAttemptsTip }}</p>
      <button :disabled="busy">{{ t.mfaEnableSubmit }}</button>
      <button :disabled="busy" type="button" @click="cancelSetup">{{ t.cancel }}</button>
    </form>
    <button v-else-if="status" :disabled="busy" type="button" @click="startSetup">
      {{ t.mfaStart }}
    </button>
  </div>
</template>

<style scoped>
.mfa-settings h4 {
  margin: 0 0 8px;
}

.mfa-settings h5 {
  margin: 12px 0 4px;
  font-size: 15px;
}

.mfa-settings button {
  padding: 10px 16px;
  margin-block: 6px;
  margin-inline: 0 6px;
  font: inherit;
  cursor: pointer;
  background: white;
  border: 1px solid #c8d5eb;
  border-radius: 9px;
}

.mfa-settings button:disabled {
  cursor: default;
  opacity: 0.5;
}

.mfa-settings button.danger {
  color: white;
  background: #c2372b;
  border-color: #c2372b;
}

.mfa-settings form {
  max-width: 420px;
}

.mfa-settings label {
  display: grid;
  gap: 7px;
  margin: 12px 0;
}

.mfa-settings input {
  max-width: 100%;
  padding: 11px;
  font: inherit;
  background: white;
  border: 1px solid #c8d5eb;
  border-radius: 8px;
}

.mfa-settings [role='status'] {
  color: #24417a;
  overflow-wrap: anywhere;
}

.mfa-muted {
  color: #617087;
}

.mfa-warning {
  color: #a3261b;
}

.mfa-tag {
  padding: 2px 8px;
  margin-inline-start: 6px;
  font-size: 13px;
  font-weight: 400;
  color: #8a5a00;
  background: #fff4dc;
  border-radius: 999px;
}

.mfa-tag.on {
  color: #1d6b3a;
  background: #e3f5e9;
}

.mfa-setup img {
  display: block;
}

.mfa-setup dl {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: 6px 12px;
  align-items: center;
}

.mfa-setup dd {
  margin: 0;
}

.mfa-secret {
  font-family: monospace;
  font-size: 15px;
  overflow-wrap: anywhere;
}

.mfa-recovery ul {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
  max-width: 360px;
  padding: 12px 16px;
  margin: 12px 0;
  font-family: monospace;
  font-size: 15px;
  list-style: none;
  background: white;
  border: 1px solid #dce3ef;
  border-radius: 8px;
}
</style>
