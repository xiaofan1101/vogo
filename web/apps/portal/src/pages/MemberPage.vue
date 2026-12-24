<script lang="ts" setup>
import type { LegalVersions, MemberNoticeItem } from '../api';

import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import {
  changePasswordApi,
  checkinApi,
  loginApi,
  markMemberNoticesReadApi,
  registerApi,
  updateProfileApi,
} from '../api';
import { authCopy, authError } from '../auth-copy';
import ImageCaptchaField from '../components/ImageCaptchaField.vue';
import LegalConsent from '../components/LegalConsent.vue';
import MemberMfaSettings from '../components/MemberMfaSettings.vue';
import MemberMfaVerify from '../components/MemberMfaVerify.vue';
import SafeMarkdown from '../components/SafeMarkdown.vue';
import { copy, interpolate } from '../copy';
import { useLoginCaptcha } from '../member/use-login-captcha';
import { useMember } from '../member/use-member';
import MemberAuthPanel from '../MemberAuthPanel.vue';
import { usePageMeta } from '../site/page-meta';
import { useSite } from '../site/use-site';
import { formatLocalDateTime } from '../time-text';

defineOptions({ name: 'PortalMemberPage' });

type MemberTab = 'balance' | 'checkin' | 'notices' | 'points' | 'profile' | 'security';

const MEMBER_TABS: MemberTab[] = ['profile', 'checkin', 'points', 'balance', 'notices', 'security'];
const TAB_LABELS: Record<MemberTab, string> = {
  balance: copy.balanceHistory,
  checkin: copy.checkin,
  notices: copy.notices,
  points: copy.pointsHistory,
  profile: copy.profile,
  security: copy.security,
};
const FEEDBACK_MS = 4000;
// 第三方授权固定回跳此路径；已登录会员从这里回来是在做绑定或再验证，需要停在“账号安全”让安全面板处理回调。
const MEMBER_CALLBACK_PATH = '/auth/member/callback';

const member = useMember();
const route = useRoute();
const {
  captcha,
  handleLoginFailure,
  params: captchaParams,
  refresh: refreshCaptcha,
  required: captchaRequired,
} = useLoginCaptcha();
const profile = computed(() => member.state.profile);
const authMode = ref<'login' | 'register'>('login');
const authLoading = ref(false);
const memberTab = ref<MemberTab>(route.path === MEMBER_CALLBACK_PATH ? 'security' : 'profile');
const feedback = ref('');
const feedbackIsError = ref(false);
const activeNoticeId = ref('');
// 第一步（密码、短信、第三方或扫码）通过但会员开启了二次验证时的票据；有值时显示第二步，代替登录表单。
const mfaTicket = ref('');
const emptyAuthForm = () => ({
  birthday: '',
  nickname: '',
  password: '',
  realName: '',
  username: '',
});
const authForm = reactive(emptyAuthForm());
// 注册须勾选同意用户协议和隐私政策；版本在显示同意选项时读取，随注册请求提交。
const legalAgreed = ref(false);
const legalVersions = ref<LegalVersions>();
// 联系手机号由后台录入，门户只显示；登录手机号在“账号安全”里经短信验证后绑定。
// 邮箱也只显示，在“账号安全”里用验证码更换或解除。
const profileForm = reactive({
  birthday: '',
  gender: 0,
  nickname: '',
  realName: '',
});
const emptyPasswordForm = () => ({ newPassword: '', oldPassword: '' });
const passwordForm = reactive(emptyPasswordForm());
const activeNotice = computed(() =>
  member.state.notices.find((item) => item.id === activeNoticeId.value),
);

// 未登录时这一页是登录或注册，登录后是会员中心。
function pageName() {
  if (profile.value) return copy.member;
  return authMode.value === 'register' ? copy.register : copy.login;
}
usePageMeta(() => ({ name: pageName() }));

const site = useSite();
const heading = computed(() => {
  if (profile.value) return copy.member;
  const title = authMode.value === 'register' ? copy.registerTitle : copy.loginTitle;
  return interpolate(title, { name: site.siteName() });
});

watch(
  profile,
  (value) => {
    if (!value) return;
    Object.assign(profileForm, {
      birthday: value.birthday || '',
      gender: value.gender,
      nickname: value.nickname || '',
      realName: value.realName || '',
    });
  },
  { immediate: true },
);

// 会员会话结束后清空上一个会员留在页面上的输入（登录名、密码、改密表单）和打开的公告，回到默认页签。
watch(
  () => member.state.session,
  () => {
    Object.assign(authForm, emptyAuthForm());
    Object.assign(passwordForm, emptyPasswordForm());
    activeNoticeId.value = '';
    memberTab.value = 'profile';
    mfaTicket.value = '';
  },
);

function setFeedback(value: string, isError = false) {
  feedback.value = value;
  feedbackIsError.value = isError;
  window.setTimeout(() => {
    if (feedback.value === value) feedback.value = '';
  }, FEEDBACK_MS);
}

/** 执行会员操作；失败时把原因提示给会员，而不是只留在控制台里。 */
async function runAction(work: () => Promise<void>) {
  try {
    await work();
  } catch (error) {
    setFeedback(authError(error), true);
  }
}

async function handleAuth() {
  const versions = legalVersions.value;
  if (authMode.value === 'register' && (!legalAgreed.value || !versions)) {
    setFeedback(authError(new Error('legal_consent_required')), true);
    return;
  }
  authLoading.value = true;
  await runAction(async () => {
    try {
      if (authMode.value === 'register' && versions) {
        await registerApi({ ...authForm, agreed: true, ...versions });
        legalAgreed.value = false;
        authMode.value = 'login';
        setFeedback(copy.registerHint);
        return;
      }
      try {
        const result = await loginApi({ ...authForm, ...captchaParams() });
        if (result.mfaRequired) {
          startMfa(result.mfaTicket);
          return;
        }
        await member.load();
        if (result.restored) setFeedback(copy.accountRestored);
      } catch (error) {
        // 验证码用过即作废：服务端要求验证码时显示，显示着时每次失败都换一张。
        await handleLoginFailure(error);
        throw error;
      }
    } finally {
      // 密码只用于这一次请求，不留在页面状态里。
      authForm.password = '';
      authLoading.value = false;
    }
  });
}

function saveProfile() {
  return runAction(async () => {
    // 门户没有头像上传入口，保存资料时带上现有头像，否则后端会把头像清空。
    await updateProfileApi({
      ...profileForm,
      avatarAttachmentId: profile.value?.avatarAttachmentId || undefined,
    });
    await member.load();
    setFeedback(copy.profileSaved);
  });
}

function changePassword() {
  if (!passwordForm.oldPassword || !passwordForm.newPassword) return;
  return runAction(async () => {
    await changePasswordApi(passwordForm);
    member.clear();
    setFeedback(copy.passwordChanged);
  });
}

// 注销立即生效，服务端会话已全部失效：清掉本地登录状态并提示。
function accountDeleted() {
  member.clear();
  setFeedback(copy.accountDeleted);
}

// 短信、第三方、扫码登录或二次验证成功，浏览器已建立会话；恢复了本人注销的账号时提示。
async function signedIn(restored: boolean) {
  await member.load();
  if (restored) setFeedback(copy.accountRestored);
}

// 任一登录方式的第一步要求二次验证：进入第二步。没有票据时无法继续，按登录失败处理。
function startMfa(ticket: string | undefined) {
  if (!ticket) {
    setFeedback(authCopy.failed, true);
    return;
  }
  mfaTicket.value = ticket;
}

// 二次验证通过后按登录成功处理。
async function mfaVerified(restored: boolean) {
  mfaTicket.value = '';
  await signedIn(restored);
}

// 票据失效：回到第一步，告诉会员要重新登录。
function mfaExpired() {
  mfaTicket.value = '';
  setFeedback(authError(new Error('mfa_ticket_invalid')), true);
}

function doCheckin() {
  return runAction(async () => {
    await checkinApi();
    await member.load();
  });
}

function showNotice(notice: MemberNoticeItem) {
  activeNoticeId.value = notice.id;
  if (notice.isRead) return;
  return runAction(async () => {
    await markMemberNoticesReadApi([notice.id]);
    await member.load();
  });
}

onMounted(member.load);
</script>

<template>
  <section class="page member-section" :aria-busy="member.state.loading">
    <div
      v-if="feedback"
      class="feedback"
      :class="{ 'feedback-error': feedbackIsError }"
      :role="feedbackIsError ? 'alert' : 'status'"
    >
      {{ feedback }}
    </div>
    <div class="page-heading">
      <h1>{{ heading }}</h1>
      <p v-if="profile">{{ copy.authHint }}</p>
    </div>
    <section v-if="profile?.mustChangePassword || profile?.mfaSetupRequired" class="auth-box">
      <form v-if="profile.mustChangePassword" class="form-grid" @submit.prevent="changePassword">
        <p>{{ authCopy.passwordGate }}</p>
        <label
          >{{ copy.oldPassword
          }}<input
            v-model="passwordForm.oldPassword"
            type="password"
            autocomplete="current-password"
            required
            maxlength="128"
        /></label>
        <label
          >{{ copy.newPassword
          }}<input
            v-model="passwordForm.newPassword"
            type="password"
            autocomplete="new-password"
            required
            maxlength="128"
        /></label>
        <button type="submit" class="primary-btn" :disabled="member.state.loading">
          {{ copy.changePassword }}
        </button>
      </form>
      <template v-else>
        <p>{{ authCopy.mfaGate }}</p>
        <MemberMfaSettings @saved="member.load" @mfa-disabled="member.clear" />
      </template>
      <button type="button" class="logout-button" @click="runAction(member.logout)">
        {{ copy.logout }}
      </button>
    </section>
    <div v-else-if="profile" class="member-center">
      <aside class="member-sidebar">
        <div class="member-identity">
          <img v-if="profile.avatarUrl" :alt="copy.member" :src="profile.avatarUrl" />
          <div>
            <h3>{{ profile.nickname || profile.username }}</h3>
            <p>{{ copy.memberId }}: {{ profile.userId }}</p>
          </div>
        </div>
        <div class="member-metrics">
          <span
            ><small>{{ copy.points }}</small
            ><strong>{{ profile.points }}</strong></span
          >
          <span
            ><small>{{ copy.balance }}</small
            ><strong>{{ profile.balance }}</strong></span
          >
        </div>
        <button
          v-for="tab in MEMBER_TABS"
          :key="tab"
          :class="{ active: memberTab === tab }"
          type="button"
          @click="memberTab = tab"
        >
          {{ TAB_LABELS[tab] }}
        </button>
        <button class="logout-button" type="button" @click="runAction(member.logout)">
          {{ copy.logout }}
        </button>
      </aside>
      <div class="member-content">
        <form v-if="memberTab === 'profile'" class="form-grid" @submit.prevent="saveProfile">
          <label>{{ copy.nickname }}<input v-model="profileForm.nickname" /></label>
          <label>{{ copy.realName }}<input v-model="profileForm.realName" /></label>
          <label>
            {{ copy.phone
            }}<input :value="profile?.phone || ''" readonly :title="copy.contactPhoneHint" />
          </label>
          <label>
            <span>
              {{ copy.email }}
              <small v-if="profile?.email" class="email-state">
                {{ profile.emailVerified ? copy.emailVerified : copy.emailUnverified }}
              </small>
            </span>
            <input :value="profile?.email || ''" readonly :title="copy.emailHint" />
          </label>
          <label>{{ copy.birthday }}<input v-model="profileForm.birthday" type="date" /></label>
          <label>
            {{ copy.gender }}
            <select v-model="profileForm.gender">
              <option :value="0">-</option>
              <option :value="1">{{ copy.genderMale }}</option>
              <option :value="2">{{ copy.genderFemale }}</option>
            </select>
          </label>
          <button class="primary-btn" type="submit">{{ copy.save }}</button>
        </form>
        <div v-else-if="memberTab === 'checkin'" class="checkin-card">
          <h3>{{ member.state.checkin?.checkedIn ? copy.checkinDone : copy.checkin }}</h3>
          <p>
            {{
              interpolate(copy.checkinReward, { points: member.state.checkin?.rewardPoints || 0 })
            }}
          </p>
          <button
            class="primary-btn"
            :disabled="member.state.checkin?.checkedIn"
            type="button"
            @click="doCheckin"
          >
            {{ member.state.checkin?.checkedIn ? copy.checkinDone : copy.checkinNow }}
          </button>
        </div>
        <div v-else-if="memberTab === 'points'" class="data-table">
          <div class="table-row table-head">
            <span>{{ copy.content }}</span
            ><span>{{ copy.points }}</span> <span>{{ copy.pointsBalance }}</span
            ><span>{{ copy.time }}</span>
          </div>
          <div v-for="item in member.state.pointsLogs" :key="item.id" class="table-row">
            <span>{{ item.reason || item.changeType }}</span
            ><span>{{ item.points }}</span> <span>{{ item.balance }}</span
            ><span>{{ formatLocalDateTime(item.createdAt) }}</span>
          </div>
          <p v-if="member.state.pointsLogs.length === 0">{{ copy.noData }}</p>
        </div>
        <div v-else-if="memberTab === 'balance'" class="data-table">
          <div class="table-row table-head">
            <span>{{ copy.content }}</span
            ><span>{{ copy.balanceBefore }}</span> <span>{{ copy.balanceAfter }}</span
            ><span>{{ copy.amount }}</span>
          </div>
          <div v-for="item in member.state.balanceLogs" :key="item.id" class="table-row">
            <span>{{ item.reason || item.changeType }}</span
            ><span>{{ item.beforeBalance }}</span> <span>{{ item.afterBalance }}</span
            ><span>{{ item.amount }}</span>
          </div>
          <p v-if="member.state.balanceLogs.length === 0">{{ copy.noData }}</p>
        </div>
        <div v-else-if="memberTab === 'notices'" class="notice-layout">
          <div class="notice-list">
            <button
              v-for="item in member.state.notices"
              :key="item.id"
              :class="{ active: activeNoticeId === item.id }"
              type="button"
              @click="showNotice(item)"
            >
              <strong>{{ item.title }}</strong>
              <span>{{ item.isRead ? copy.read : copy.unread }}</span>
            </button>
            <p v-if="member.state.notices.length === 0">{{ copy.noData }}</p>
          </div>
          <SafeMarkdown v-if="activeNotice" :content="activeNotice.content">
            <h3>{{ activeNotice.title }}</h3>
          </SafeMarkdown>
        </div>
        <form
          v-else-if="member.state.hasLocalPassword"
          class="security-form"
          @submit.prevent="changePassword"
        >
          <label>
            {{ copy.oldPassword }}<input v-model="passwordForm.oldPassword" type="password" />
          </label>
          <label>
            {{ copy.newPassword }}<input v-model="passwordForm.newPassword" type="password" />
          </label>
          <button class="primary-btn" type="submit">{{ copy.changePassword }}</button>
        </form>
      </div>
    </div>
    <MemberMfaVerify
      v-else-if="mfaTicket"
      :ticket="mfaTicket"
      @cancel="mfaTicket = ''"
      @expired="mfaExpired"
      @verified="mfaVerified"
    />
    <form v-else class="auth-box" @submit.prevent="handleAuth">
      <div class="auth-tabs">
        <button :class="{ active: authMode === 'login' }" type="button" @click="authMode = 'login'">
          {{ copy.login }}
        </button>
        <button
          :class="{ active: authMode === 'register' }"
          type="button"
          @click="authMode = 'register'"
        >
          {{ copy.register }}
        </button>
      </div>
      <label>
        {{ copy.username }}<input v-model="authForm.username" autocomplete="username" />
      </label>
      <label>
        {{ copy.password
        }}<input
          v-model="authForm.password"
          :autocomplete="authMode === 'login' ? 'current-password' : 'new-password'"
          type="password"
        />
      </label>
      <ImageCaptchaField
        v-if="authMode === 'login' && captchaRequired"
        v-model="captcha.answer"
        :image="captcha.image"
        :loading="captcha.loading"
        @refresh="refreshCaptcha"
      />
      <template v-if="authMode === 'register'">
        <label
          >{{ copy.nickname }}<input v-model="authForm.nickname" autocomplete="nickname"
        /></label>
        <label>{{ copy.realName }}<input v-model="authForm.realName" autocomplete="name" /></label>
        <label>{{ copy.birthday }}<input v-model="authForm.birthday" type="date" /></label>
        <LegalConsent v-model:agreed="legalAgreed" v-model:versions="legalVersions" />
      </template>
      <button class="primary-btn full" :disabled="authLoading" type="submit">
        {{ authLoading ? copy.process : authMode === 'login' ? copy.login : copy.register }}
      </button>
    </form>
    <MemberAuthPanel
      v-if="
        !mfaTicket &&
        !profile?.mustChangePassword &&
        !profile?.mfaSetupRequired &&
        (!profile || memberTab === 'security')
      "
      :authenticated="!!profile"
      :profile="profile"
      @account-deleted="accountDeleted"
      @credentials-changed="member.clear"
      @mfa-required="startMfa"
      @profile-changed="member.load"
      @security-loaded="member.setHasLocalPassword"
      @signed-in="signedIn"
    />
  </section>
</template>
