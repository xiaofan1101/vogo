<script setup lang="ts">
import type { LegalVersions, MemberProfile, PasswordForgotOptions } from './api';
import type {
  AuthOptions,
  AuthProvider,
  AuthResult,
  PendingAuth,
  QRState,
  SecurityInfo,
} from './member-auth';

import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import QRCode from 'qrcode';

import { getPasswordForgotOptionsApi } from './api';
import { authError, providerNames, authCopy as t } from './auth-copy';
import LegalConsent from './components/LegalConsent.vue';
import MemberMfaSettings from './components/MemberMfaSettings.vue';
import MemberPasswordForgot from './components/MemberPasswordForgot.vue';
import { interpolate } from './copy';
import {
  authPost,
  challengeFor,
  clearPending,
  getAuthOptionsApi,
  getQRStatusApi,
  getSecurityApi,
  newProof,
  readPending,
  sceneFor,
  storePending,
} from './member-auth';

defineOptions({ name: 'MemberAuthPanel' });
// profile 提供邮箱状态、积分和余额，用于更换邮箱和注销账号；未登录时为空。
const props = defineProps<{ authenticated: boolean; profile?: MemberProfile }>();
const emit = defineEmits<{
  accountDeleted: [];
  credentialsChanged: [];
  /** 登录第一步通过但会员开启了二次验证：由会员页进入第二步。 */
  mfaRequired: [ticket: string];
  profileChanged: [];
  securityLoaded: [hasLocalPassword: boolean];
  signedIn: [restored: boolean];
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
// 更换邮箱：新邮箱、收到的验证码和重新获取的倒计时；注销账号：会员输入的本人账号。
const email = reactive({ address: '', code: '', sent: false, until: 0, remaining: 0 });
const deleteUsername = ref('');
const deleteBlocked = computed(() => (props.profile?.balance ?? 0) > 0);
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
  ...(security.value?.hasLocalPassword ? [] : [{ value: 'set_password', label: t.setPassword }]),
  {
    value: 'change_email',
    label: props.profile?.email ? t.changeEmail : t.bindEmail,
    disabled: !props.profile?.emailChangeAvailable,
  },
  ...(props.profile?.email ? [{ value: 'unbind_email', label: t.unbindEmail }] : []),
  { value: 'delete_account', label: t.deleteTitle, disabled: deleteBlocked.value },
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
  Object.assign(email, { address: '', code: '', sent: false });
  deleteUsername.value = '';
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
  } catch (error) {
    showError(error);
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
// 凭据变了或关闭了二次验证，服务端让本人所有会话失效：按会话失效处理，提示重新登录。
function changed(notice: string = t.relogin) {
  clearPending();
  grant.value = '';
  confirmation.value = undefined;
  message.value = notice;
  emit('credentialsChanged');
}
// 登录流程的第一步走完（已建立会话或转入二次验证）：清掉本浏览器的授权凭据、确认框和扫码状态，回到会员页。
function leaveLoginFlow() {
  clearPending();
  confirmation.value = undefined;
  stopPoll();
  qr.value = undefined;
  void router.replace('/member');
}
async function receive(result: AuthResult, kind: 'oauth' | 'qr' | 'sms') {
  if (result.status === 'authenticated') {
    leaveLoginFlow();
    emit('signedIn', !!result.restored);
    return;
  }
  if (result.status === 'mfa_required') {
    if (!result.mfaTicket) throw new Error(t.failed);
    leaveLoginFlow();
    emit('mfaRequired', result.mfaTicket);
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
  throw new Error(t.failed);
}
async function social(provider: AuthProvider, purpose: 'bind' | 'login' | 'reauth') {
  await run(async () => {
    const scene = sceneFor(provider, userAgent);
    if (!scene) throw new Error(t.unavailable);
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
  if (!endpoint) throw new Error(t.failed);
  await authPost(endpoint, body);
  newPassword.value = '';
  changed();
}
async function sendEmailCode() {
  await run(async () => {
    if (Date.now() < email.until) return;
    const result = await authPost<{ expiresIn: number; retryAfter: number }>('email/code', {
      grant: grant.value,
      email: email.address,
    });
    email.sent = true;
    email.code = '';
    email.until = Date.now() + result.retryAfter * 1000;
    email.remaining = result.retryAfter;
    message.value = interpolate(t.emailCodeSent, { minutes: Math.round(result.expiresIn / 60) });
  });
}
// 邮箱改动不影响登录会话：完成后回到默认操作并刷新资料。
function finishProfileAction(done: string) {
  resetAction('bind');
  message.value = done;
  emit('profileChanged');
}
async function changeEmail() {
  await run(async () => {
    await authPost('email/change', { grant: grant.value, email: email.address, code: email.code });
    finishProfileAction(t.emailChanged);
  });
}
async function unbindEmail() {
  await run(async () => {
    await authPost('email/unbind', { grant: grant.value });
    finishProfileAction(t.emailRemoved);
  });
}
async function deleteAccount() {
  await run(async () => {
    await authPost('account/delete', { grant: grant.value, username: deleteUsername.value });
    clearPending();
    endSession();
    emit('accountDeleted');
  });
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
    } catch (error) {
      showError(error);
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
  } catch (error) {
    showError(error);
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
    const { scanUrl } = qr.value;
    if (!scanUrl) throw new Error(t.qrMissing);
    qrImage.value = await QRCode.toDataURL(scanUrl, { width: 240, margin: 2 });
    poll = window.setTimeout(pollQR, 2000);
  });
}
function cancelConfirmation() {
  confirmation.value = undefined;
  clearPending();
  void router.replace('/member');
  void cancelQR();
}
// 会员会话结束（退出、改密、会话失效）时清掉上一个会员留下的号码、验证码、授权凭据和安全信息；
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
  Object.assign(email, { address: '', code: '', sent: false, until: 0, remaining: 0 });
  deleteUsername.value = '';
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
    email.remaining = Math.max(0, Math.ceil((email.until - Date.now()) / 1000));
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
      const { verifier } = pending.value;
      await run(async () => {
        await receive(
          await authPost<AuthResult>('oauth/complete', {
            ticket,
            verifier,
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
    :class="{ 'is-guest': !authenticated }"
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
      <MemberMfaSettings class="account-section" @mfa-disabled="changed(t.mfaDisabledRelogin)" />
      <div v-if="profile" class="account-section">
        <h4>{{ t.emailTitle }}</h4>
        <p>
          {{ profile.email || t.emailNone }}
          <span v-if="profile.email" class="auth-tag" :class="{ verified: profile.emailVerified }">
            {{ profile.emailVerified ? t.emailVerified : t.emailUnverified }}
          </span>
        </p>
        <p v-if="!profile.emailChangeAvailable" class="auth-muted">{{ t.emailUnavailable }}</p>
      </div>
      <div v-if="profile" class="account-section danger-zone">
        <h4>{{ t.deleteTitle }}</h4>
        <p>
          {{
            interpolate(t.deleteConsequences, {
              days: profile.deletedReleaseDays,
              points: profile.points,
              years: profile.deletedRetentionYears,
            })
          }}
        </p>
        <p v-if="deleteBlocked" class="auth-warning">
          {{ interpolate(t.deleteBlocked, { balance: profile.balance }) }}
        </p>
      </div>
      <label
        >{{ t.selectAction
        }}<select
          :value="action + (target ? `:${target}` : '')"
          @change="resetAction(($event.target as HTMLSelectElement).value)"
        >
          <option
            v-for="item in actionOptions"
            :key="item.value"
            :value="item.value"
            :disabled="item.disabled"
          >
            {{ item.label }}
          </option>
        </select></label
      >
      <div v-if="!grant" class="auth-proof">
        <p>{{ t.passwordHint }}</p>
        <form v-if="security.hasLocalPassword" @submit.prevent="passwordProof">
          <label
            >{{ t.password
            }}<input
              v-model="password"
              type="password"
              autocomplete="current-password"
              required /></label
          ><button :disabled="busy">{{ t.verify }}</button>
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
        <label
          >{{ t.newPassword
          }}<input
            v-model="newPassword"
            autocomplete="new-password"
            type="password"
            minlength="8"
            maxlength="128"
            required /></label
        ><button :disabled="busy">{{ t.setPassword }}</button>
      </form>
      <div v-else-if="action === 'change_email' && grant" class="email-form">
        <label
          >{{ t.newEmail
          }}<input
            v-model="email.address"
            type="email"
            autocomplete="email"
            maxlength="160"
            required
            :disabled="busy"
        /></label>
        <button :disabled="busy || email.remaining > 0 || !email.address" @click="sendEmailCode">
          {{ email.remaining > 0 ? `${email.remaining} ${t.cooldown}` : t.send }}
        </button>
        <button
          v-if="!email.sent && profile?.email && !profile.emailVerified"
          type="button"
          :disabled="busy"
          @click="
            email.address = profile.email;
            email.sent = true;
          "
        >
          {{ t.existing }}
        </button>
        <form v-if="email.sent" @submit.prevent="changeEmail">
          <label
            >{{ t.code
            }}<input
              v-model="email.code"
              inputmode="numeric"
              autocomplete="one-time-code"
              pattern="[0-9]{6}"
              maxlength="6"
              required /></label
          ><button :disabled="busy">{{ t.emailSubmit }}</button>
        </form>
      </div>
      <button v-else-if="action === 'unbind_email' && grant" :disabled="busy" @click="unbindEmail">
        {{ t.unbindEmail }}
      </button>
      <form
        v-else-if="action === 'delete_account' && grant && profile"
        class="danger-zone"
        @submit.prevent="deleteAccount"
      >
        <label
          >{{ interpolate(t.deleteConfirm, { username: profile.username })
          }}<input v-model="deleteUsername" autocomplete="off" maxlength="100" required
        /></label>
        <button
          class="danger"
          :disabled="
            busy ||
            deleteBlocked ||
            deleteUsername.trim().toLowerCase() !== profile.username.toLowerCase()
          "
        >
          {{ t.deleteSubmit }}
        </button>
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
            }}<span v-if="provider.migrationUntil"> · {{ t.legacy }}</span></button
          ><small v-if="!sceneFor(provider, userAgent)">{{ t.unavailable }}</small
          ><button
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
      <label
        >{{ t.phone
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
        <label
          >{{ t.code
          }}<input
            v-model="sms.code"
            inputmode="numeric"
            autocomplete="one-time-code"
            pattern="[0-9]{6}"
            maxlength="6"
            required /></label
        ><button :disabled="busy">{{ t.verify }}</button>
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
        {{ confirmation.status === 'binding_required' ? t.continue : t.confirm }}</button
      ><button @click="cancelConfirmation">{{ t.cancel }}</button>
    </div>
  </section>
</template>

<style scoped>
.member-auth-panel {
  max-width: 740px;
  padding: 24px;
  margin: 24px auto;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 14px;
}

/* 登录页上与账号密码表单同宽，读起来是同一列。 */
.member-auth-panel.is-guest {
  max-width: 440px;
}

.member-auth-panel h3 {
  margin: 0 0 18px;
  font-size: 16px;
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
  margin-block: 6px;
  margin-inline: 0 6px;
  font: inherit;
  color: var(--text);
  cursor: pointer;
  background: var(--surface);
  border: 1px solid var(--border);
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
  color: var(--text);
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 8px;
}

.sms-form,
.auth-confirm,
.auth-proof {
  padding-top: 12px;
  margin-top: 20px;
  border-top: 1px solid var(--border);
}

.auth-muted,
small {
  color: var(--text-muted);
}

.account-section {
  padding-top: 12px;
  margin-top: 16px;
  border-top: 1px solid var(--border);
}

.account-section h4 {
  margin: 0 0 8px;
}

.auth-tag {
  padding: 2px 8px;
  margin-inline-start: 6px;
  font-size: 13px;
  color: #8a5a00;
  background: #fff4dc;
  border-radius: 999px;
}

.auth-tag.verified {
  color: #1d6b3a;
  background: #e3f5e9;
}

.auth-warning {
  color: #a3261b;
}

.member-auth-panel button.danger {
  color: white;
  background: #c2372b;
  border-color: #c2372b;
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
  color: var(--text);
  overflow-wrap: anywhere;
}
</style>
