<script setup lang="ts">
import type { LegalVersions, PasswordForgotOptions } from './api';

import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import QRCode from 'qrcode';

import { getPasswordForgotOptionsApi } from './api';
import { authError, providerNames, authCopy as t } from './auth-copy';
import LegalConsent from './components/LegalConsent.vue';
import MemberPasswordForgot from './components/MemberPasswordForgot.vue';
import {
  type AuthOptions,
  authPost,
  type AuthProvider,
  type AuthResult,
  challengeFor,
  clearPending,
  getAuthOptionsApi,
  getQRStatusApi,
  getSecurityApi,
  newProof,
  type PendingAuth,
  type QRState,
  readPending,
  sceneFor,
  type SecurityInfo,
  storePending,
} from './member-auth';

defineOptions({ name: 'MemberAuthPanel' });
const props = defineProps<{ authenticated: boolean }>();
const emit = defineEmits<{
  credentialsChanged: [];
  securityLoaded: [hasLocalPassword: boolean];
  signedIn: [];
}>();
const router = useRouter();
const userAgent = navigator.userAgent;
const options = ref<AuthOptions>({
  providers: [],
  sms: false,
  smsRegistration: false,
  allowedPrefixes: [],
});
const security = ref<SecurityInfo>();
// 找回密码只对未登录访客显示；可用方式只反映短信、邮件通道是否配置，与账号无关。
const forgot = ref<PasswordForgotOptions>({ email: false, sms: false });
const canForgot = computed(() => !props.authenticated && (forgot.value.sms || forgot.value.email));
// 首次注册须勾选同意用户协议和隐私政策；版本在显示同意选项时读取，随注册确认提交。
const accepted = ref(false);
const legalVersions = ref<LegalVersions>();
const busy = ref(false);
const message = ref('');
const action = ref('bind');
const grant = ref('');
const newPassword = ref('');
const password = ref('');
const target = ref('');
const pending = ref<PendingAuth>();
const confirmation = ref<AuthResult>();
const confirmationKind = ref<'oauth' | 'qr' | 'sms'>('oauth');
const sms = reactive({
  phone: '',
  code: '',
  id: '',
  verifier: '',
  requestId: '',
  purpose: 'login',
  until: 0,
  remaining: 0,
});
const qr = ref<QRState>();
const qrImage = ref('');
const qrProof = ref('');
const qrVerifier = ref('');
let alive = true;
let poll: number | undefined;
let ticker: number | undefined;
const visibleProviders = computed(() =>
  options.value.providers.filter(
    (p) => p.provider !== 'wechat_mp' || /MicroMessenger/i.test(navigator.userAgent),
  ),
);
const actionOptions = computed(() => [
  { value: 'bind', label: t.bind },
  ...(security.value?.identities
    .filter((i) => i.status === 'active')
    .map((i) => ({ value: `unbind:${i.id}`, label: `${t.unbind} ${providerNames[i.provider]}` })) ||
    []),
  {
    value: security.value?.phone ? 'change_phone' : 'bind_phone',
    label: security.value?.phone ? t.changePhone : t.bindPhone,
  },
  ...(security.value?.phone ? [{ value: 'unbind_phone', label: t.unbindPhone }] : []),
  ...(!security.value?.hasLocalPassword ? [{ value: 'set_password', label: t.setPassword }] : []),
]);
function resetAction(value: string) {
  const [next, id] = value.split(':');
  action.value = next || 'bind';
  target.value = id || '';
  grant.value = '';
  confirmation.value = undefined;
  password.value = '';
  sms.id = '';
  sms.code = '';
  message.value = '';
}
function showError(error: unknown) {
  message.value = authError(error);
}
async function run(work: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  message.value = '';
  try {
    await work();
  } catch (e) {
    showError(e);
  } finally {
    busy.value = false;
  }
}
async function refresh() {
  options.value = await getAuthOptionsApi();
  if (props.authenticated) {
    security.value = await getSecurityApi();
    emit('securityLoaded', security.value.hasLocalPassword);
  } else {
    forgot.value = await getPasswordForgotOptionsApi();
  }
}
function changed() {
  clearPending();
  grant.value = '';
  confirmation.value = undefined;
  message.value = t.relogin;
  emit('credentialsChanged');
}
async function receive(result: AuthResult, kind: 'oauth' | 'qr' | 'sms') {
  if (result.accessToken) {
    localStorage.setItem('portalToken', result.accessToken);
    clearPending();
    confirmation.value = undefined;
    stopPoll();
    qr.value = undefined;
    void router.replace('/member');
    emit('signedIn');
    return;
  }
  if (result.status === 'reauthenticated') {
    grant.value = result.grant || '';
    clearPending();
    message.value = t.proofReady;
    return;
  }
  if (result.status === 'registration_required' || result.status === 'binding_required') {
    confirmation.value = result;
    confirmationKind.value = kind;
    accepted.value = false;
    return;
  }
  if (result.status === 'phone_verified') {
    await finishCredential(result.grant);
    return;
  }
  throw Error(t.failed);
}
async function social(provider: AuthProvider, purpose: 'bind' | 'login' | 'reauth') {
  await run(async () => {
    const scene = sceneFor(provider, userAgent);
    if (!scene) throw Error(t.unavailable);
    const verifier = newProof();
    const result = await authPost<{ entryUrl: string; flowId: string }>('oauth/start', {
      providerId: provider.id,
      purpose,
      action: action.value,
      scene,
      challenge: await challengeFor(verifier),
    });
    storePending({
      flowId: result.flowId,
      verifier,
      purpose,
      action: action.value,
      grant: grant.value,
      target: target.value,
      createdAt: Date.now(),
    });
    location.assign(result.entryUrl);
  });
}
async function passwordProof() {
  await run(async () => {
    const result = await authPost<{ grant: string }>('security/reauth/password', {
      password: password.value,
      action: action.value,
    });
    password.value = '';
    grant.value = result.grant;
    message.value = t.proofReady;
  });
}
async function sendCode(purpose: string) {
  await run(async () => {
    if (Date.now() < sms.until) return;
    sms.verifier = newProof();
    sms.requestId = newProof();
    sms.purpose = purpose;
    const result = await authPost<{
      challengeId: string;
      deliveryStatus: string;
      retryAfter: number;
    }>('sms/send', {
      phone: sms.phone,
      purpose,
      action: action.value,
      requestId: sms.requestId,
      challenge: await challengeFor(sms.verifier),
    });
    sms.id = result.challengeId;
    sms.until = Date.now() + result.retryAfter * 1000;
    sms.code = '';
    message.value = result.deliveryStatus === 'sent' ? t.codeSent : t.codeUnknown;
  });
}
async function verifyCode() {
  await run(async () => {
    const result = await authPost<AuthResult>('sms/verify', {
      challengeId: sms.id,
      code: sms.code,
      verifier: sms.verifier,
    });
    sms.code = '';
    await receive(result, 'sms');
  });
}
async function finishCredential(newGrant?: string) {
  const body = {
    grant: grant.value,
    newGrant,
    challengeId: sms.id,
    identityId: target.value,
    password: newPassword.value,
  };
  const path: Record<string, string> = {
    bind_phone: 'phone/bind',
    change_phone: 'phone/change',
    unbind_phone: 'phone/unbind',
    unbind: 'identities/unbind',
    set_password: 'password/set',
  };
  const endpoint = path[action.value];
  if (!endpoint) throw Error(t.failed);
  await authPost(endpoint, body);
  newPassword.value = '';
  changed();
}
async function confirm() {
  await run(async () => {
    if (!confirmation.value) return;
    if (confirmation.value.status === 'binding_required') {
      await authPost('identities/bind/confirm', {
        grant: pending.value?.grant || grant.value,
        newGrant: confirmation.value.grant,
        verifier: pending.value?.verifier,
      });
      changed();
      return;
    }
    const versions = legalVersions.value;
    if (!accepted.value || !versions) return;
    const common = { confirm: true, ...versions };
    let result: AuthResult;
    if (confirmationKind.value === 'sms')
      result = await authPost('sms/register/confirm', {
        ...common,
        challengeId: sms.id,
        verifier: sms.verifier,
        grant: confirmation.value.grant,
      });
    else if (confirmationKind.value === 'qr')
      result = await authPost('qr/register/confirm', {
        ...common,
        id: qr.value?.id,
        verifier: qrVerifier.value,
        ticket: confirmation.value.grant,
      });
    else
      result = await authPost('oauth/register/confirm', {
        ...common,
        ticket: confirmation.value.grant,
        verifier: pending.value?.verifier,
      });
    await receive(result, confirmationKind.value);
  });
}
function stopPoll() {
  if (poll !== undefined) {
    window.clearTimeout(poll);
    poll = undefined;
  }
}
async function cancelQR() {
  stopPoll();
  const current = qr.value;
  qr.value = undefined;
  qrImage.value = '';
  confirmation.value = undefined;
  if (current)
    try {
      await authPost('qr/cancel', { id: current.id }, { 'X-Member-QR-Proof': qrProof.value });
    } catch (e) {
      showError(e);
    }
}
async function pollQR() {
  if (!qr.value || !alive) return;
  try {
    const state = await getQRStatusApi(qr.value.id, qrProof.value);
    if (!alive || !qr.value) return;
    qr.value = state;
    if (state.status === 'approved') {
      const result = await authPost<AuthResult>('qr/complete', {
        id: state.id,
        verifier: qrVerifier.value,
      });
      await receive(result, 'qr');
      return;
    }
    if (state.status !== 'pending') {
      message.value = t.qrMissing;
      return;
    }
    poll = window.setTimeout(pollQR, 2000);
  } catch (e) {
    showError(e);
    stopPoll();
  }
}
async function startQR(provider: AuthProvider) {
  await run(async () => {
    await cancelQR();
    qrProof.value = newProof();
    qrVerifier.value = newProof();
    qr.value = await authPost<QRState>('qr/start', {
      providerId: provider.id,
      pollChallenge: await challengeFor(qrProof.value),
      completionChallenge: await challengeFor(qrVerifier.value),
      deviceHint: navigator.userAgent.slice(0, 160),
    });
    qrImage.value = await QRCode.toDataURL(qr.value.scanUrl!, { width: 240, margin: 2 });
    poll = window.setTimeout(pollQR, 2000);
  });
}
function cancelConfirmation() {
  confirmation.value = undefined;
  clearPending();
  void router.replace('/member');
  void cancelQR();
}
// 会员会话结束（退出、改密、令牌失效）时清掉上一个会员留下的号码、验证码、授权凭据和安全信息；
// 面板不重建，进行中的回调和“请重新登录”提示保留。
function endSession() {
  stopPoll();
  security.value = undefined;
  action.value = 'bind';
  target.value = '';
  grant.value = '';
  confirmation.value = undefined;
  pending.value = undefined;
  accepted.value = false;
  password.value = '';
  newPassword.value = '';
  qr.value = undefined;
  qrImage.value = '';
  Object.assign(sms, {
    phone: '',
    code: '',
    id: '',
    verifier: '',
    requestId: '',
    until: 0,
    remaining: 0,
  });
}
watch(
  () => props.authenticated,
  (authenticated) => {
    if (!authenticated) endSession();
    void refresh().catch(showError);
  },
);
onMounted(async () => {
  ticker = window.setInterval(() => {
    sms.remaining = Math.max(0, Math.ceil((sms.until - Date.now()) / 1000));
  }, 1000);
  const query = new URLSearchParams(location.search);
  // 处理完回调后地址仍停在回跳路径（只去掉参数）；会话结束后面板重建时不再把它当成一次新的回调。
  if (location.pathname === '/auth/member/callback' && (query.has('flow') || query.has('ticket'))) {
    const flow = query.get('flow');
    const ticket = query.get('ticket');
    pending.value = readPending();
    void router.replace({ name: 'member-callback' });
    if (!ticket || !pending.value || pending.value.flowId !== flow) message.value = t.wrongBrowser;
    else {
      action.value = pending.value.action;
      target.value = pending.value.target || '';
      grant.value = pending.value.grant || '';
      await run(async () => {
        await receive(
          await authPost<AuthResult>('oauth/complete', {
            ticket,
            verifier: pending.value!.verifier,
          }),
          'oauth',
        );
      });
    }
  }
  await refresh().catch(showError);
});
onUnmounted(() => {
  alive = false;
  stopPoll();
  window.clearInterval(ticker);
});
</script>

<template>
  <section
    v-if="authenticated || options.sms || options.providers.length || canForgot || message"
    class="member-auth-panel"
    :aria-busy="busy"
  >
    <h3>{{ authenticated ? t.security : t.title }}</h3>
    <p v-if="message" role="status" aria-live="polite">{{ message }}</p>
    <template v-if="authenticated && security">
      <p>
        {{ security.hasLocalPassword ? t.hasPassword : t.noPassword }} ·
        {{ security.phone || t.noPhone }}
      </p>
      <p class="auth-muted">{{ t.contactHint }}</p>
      <ul>
        <li v-for="identity in security.identities" :key="identity.id">
          {{ providerNames[identity.provider] }} · {{ identity.name }}
          <span v-if="!identity.available">({{ t.unavailableSource }})</span>
        </li>
      </ul>
      <label>{{ t.selectAction
        }}<select
          :value="action + (target ? `:${target}` : '')"
          @change="resetAction(($event.target as HTMLSelectElement).value)"
        >
          <option v-for="item in actionOptions" :key="item.value" :value="item.value">
            {{ item.label }}
          </option>
        </select></label>
      <div v-if="!grant" class="auth-proof">
        <p>{{ t.passwordHint }}</p>
        <form v-if="security.hasLocalPassword" @submit.prevent="passwordProof">
          <label>{{ t.password
            }}<input
              v-model="password"
              type="password"
              autocomplete="current-password"
              required
/></label><button :disabled="busy">{{ t.verify }}</button>
        </form>
        <div class="provider-list">
          <template v-for="identity in security.identities" :key="identity.id">
            <button
              v-if="
                identity.available &&
                identity.id !== target &&
                options.providers.find((p) => p.id === identity.providerId)
              "
              :disabled="busy"
              @click="
                social(
                  options.providers.find((p) => p.id === identity.providerId)!,
                  'reauth',
                )
              "
            >
              {{ providerNames[identity.provider] }} · {{ t.socialProof }}
            </button>
          </template>
        </div>
      </div>
      <div v-else-if="action === 'bind'" class="provider-list">
        <button
          v-for="provider in visibleProviders"
          :key="provider.id"
          :disabled="busy || !sceneFor(provider, userAgent)"
          @click="social(provider, 'bind')"
        >
          {{ t.bind }} · {{ providerNames[provider.provider] }}
        </button>
      </div>
      <form
        v-else-if="action === 'set_password' && grant"
        @submit.prevent="run(() => finishCredential())"
      >
        <label>{{ t.newPassword
          }}<input
            v-model="newPassword"
            autocomplete="new-password"
            type="password"
            minlength="8"
            maxlength="128"
            required
/></label><button :disabled="busy">{{ t.setPassword }}</button>
      </form>
      <button
        v-else-if="(action === 'unbind' || action === 'unbind_phone') && grant"
        :disabled="busy"
        @click="run(() => finishCredential())"
      >
        {{ t.operation }}
      </button>
    </template>
    <template v-else-if="!authenticated">
      <div class="provider-list">
        <div v-for="provider in visibleProviders" :key="provider.id">
          <button
            :disabled="busy || !sceneFor(provider, userAgent)"
            @click="social(provider, 'login')"
          >
            {{ providerNames[provider.provider]
            }}<span v-if="provider.migrationUntil"> · {{ t.legacy }}</span>
</button><small v-if="!sceneFor(provider, userAgent)">{{ t.unavailable }}</small><button
            v-if="provider.scenes.includes('broker_qr')"
            :disabled="busy"
            @click="startQR(provider)"
          >
            {{ t.qr }}
          </button>
        </div>
      </div>
    </template>
    <div
      v-if="
        options.sms &&
        (!authenticated ||
          (!grant && security?.phone) ||
          (grant && ['bind_phone', 'change_phone'].includes(action)))
      "
      class="sms-form"
    >
      <h4>{{ authenticated && !grant ? t.currentPhone : t.sms }}</h4>
      <label>{{ t.phone
        }}<input
          v-model="sms.phone"
          type="tel"
          autocomplete="tel"
          :placeholder="`${options.allowedPrefixes[0] || '+86'} …`"
          :disabled="busy"
      /></label>
      <button
        :disabled="busy || sms.remaining > 0 || !sms.phone"
        @click="sendCode(!authenticated ? 'login' : !grant ? 'reauth' : action)"
      >
        {{ sms.remaining > 0 ? `${sms.remaining} ${t.cooldown}` : t.send }}
      </button>
      <form v-if="sms.id" @submit.prevent="verifyCode">
        <label>{{ t.code
          }}<input
            v-model="sms.code"
            inputmode="numeric"
            autocomplete="one-time-code"
            pattern="[0-9]{6}"
            maxlength="6"
            required
/></label><button :disabled="busy">{{ t.verify }}</button>
      </form>
    </div>
    <MemberPasswordForgot
      v-if="canForgot"
      :allowed-prefixes="options.allowedPrefixes"
      :options="forgot"
      @reset="message = t.forgotDone"
    />
    <div v-if="qr" class="qr-card">
      <img :src="qrImage" width="240" height="240" :alt="t.qr" /><strong>{{
        qr.displayCode
      }}</strong>
      <p>{{ t.qrHint }}</p>
      <p>{{ qr.origin }}</p>
      <p>{{ t.qrPending }}</p>
      <button @click="cancelQR">{{ t.cancel }}</button>
    </div>
    <div v-if="confirmation" class="auth-confirm" role="region" :aria-label="t.confirm">
      <p>{{ confirmation.status === 'binding_required' ? t.bindConfirm : t.registration }}</p>
      <LegalConsent
        v-if="confirmation.status === 'registration_required'"
        v-model:agreed="accepted"
        v-model:versions="legalVersions"
      />
      <button
        :disabled="
          busy || (confirmation.status === 'registration_required' && (!accepted || !legalVersions))
        "
        @click="confirm"
      >
        {{ confirmation.status === 'binding_required' ? t.continue : t.confirm }}
</button><button @click="cancelConfirmation">{{ t.cancel }}</button>
    </div>
  </section>
</template>

<style scoped>
.member-auth-panel {
  max-width: 740px;
  padding: 24px;
  margin: 24px auto;
  background: #f8faff;
  border: 1px solid #e2e9f5;
  border-radius: 18px;
}

.member-auth-panel h3 {
  margin: 0 0 18px;
}

.provider-list {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}

.provider-list > div {
  display: grid;
  gap: 8px;
  align-content: start;
}

.member-auth-panel button {
  padding: 10px 16px;
  margin: 6px 6px 6px 0;
  font: inherit;
  cursor: pointer;
  background: white;
  border: 1px solid #c8d5eb;
  border-radius: 9px;
}

.member-auth-panel button:disabled {
  cursor: default;
  opacity: 0.5;
}

.member-auth-panel label {
  display: grid;
  gap: 7px;
  margin: 12px 0;
}

.member-auth-panel input:not([type='checkbox']),
select {
  max-width: 100%;
  padding: 11px;
  font: inherit;
  background: white;
  border: 1px solid #c8d5eb;
  border-radius: 8px;
}

.sms-form,
.auth-confirm,
.auth-proof {
  padding-top: 12px;
  margin-top: 20px;
  border-top: 1px solid #dce3ef;
}

.auth-muted,
small {
  color: #617087;
}

.qr-card {
  padding: 20px;
  text-align: center;
  overflow-wrap: anywhere;
}

.qr-card img {
  display: block;
  margin: auto;
}

.qr-card strong {
  font: 600 26px monospace;
  letter-spacing: 6px;
}

.member-auth-panel form {
  max-width: 420px;
}

.member-auth-panel [role='status'] {
  color: #24417a;
  overflow-wrap: anywhere;
}
</style>
