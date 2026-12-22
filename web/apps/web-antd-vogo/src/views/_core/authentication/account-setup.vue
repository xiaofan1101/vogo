<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { LOGIN_PATH } from '@vben/constants';
import { preferences } from '@vben/preferences';
import { useAccessStore, useUserStore } from '@vben/stores';

import { message, notification } from 'ant-design-vue';

import { changeCurrentUserPasswordApi } from '#/api/system/user';
import { $t } from '#/locales';
import { useAuthStore } from '#/store';

import MfaSetupFlow from '../profile/mfa-setup-flow.vue';

defineOptions({ name: 'AccountSetup' });

/**
 * 首次登录、密码过期、被要求绑定二次验证时必须先完成的账号安全设置。留在登录页的布局里按顺序完成：
 * 先修改密码，再绑定二次验证，完成后提示以后在哪里修改，并进入首页。
 */
type Step = 'loading' | 'mfa' | 'password';

const router = useRouter();
const accessStore = useAccessStore();
const userStore = useUserStore();
const authStore = useAuthStore();

const step = ref<Step>('loading');
let finished = false;
const mfaBound = ref(false);
const submitting = ref(false);
// 刚在登录页输入的密码，用作「当前密码」；刷新页面后没有了，就请用户再输入一次。
const knownPassword = ref('');
const form = reactive({ confirmPassword: '', currentPassword: '', newPassword: '' });

const passwordNotice = computed(() => {
  if (userStore.userInfo?.passwordExpired)
    return {
      title: $t('core.accountSetup.passwordExpiredTitle'),
      description: $t('core.accountSetup.passwordExpiredDesc'),
    };
  if (userStore.userInfo?.sessionPasswordChangeRequested)
    return {
      title: $t('core.accountSetup.passwordRequestedTitle'),
      description: $t('core.accountSetup.passwordRequestedDesc'),
    };
  return {
    title: $t('core.accountSetup.passwordTitle'),
    description: $t('core.accountSetup.passwordDesc'),
  };
});

function homePath(): string {
  return userStore.userInfo?.homePath || preferences.app.defaultHomePath;
}

/** 按账号现在还差的设置决定这一步；都完成了就进入首页。 */
async function continueSetup() {
  const info = userStore.userInfo;
  if (info?.mustChangePassword) {
    step.value = 'password';
    return;
  }
  if (info?.mfaSetupRequired) {
    step.value = 'mfa';
    return;
  }
  await finish();
}

async function finish() {
  finished = true;
  authStore.takePendingPassword();
  notification.success({
    description: mfaBound.value
      ? $t('core.accountSetup.doneWithMfaDesc')
      : $t('core.accountSetup.doneDesc'),
    duration: 8,
    message: $t('core.accountSetup.doneTitle'),
  });
  await router.replace(homePath());
}

async function submitPassword() {
  const currentPassword = knownPassword.value || form.currentPassword;
  if (!currentPassword || !form.newPassword) {
    message.warning($t('core.accountSetup.passwordRequired'));
    return;
  }
  if (form.newPassword !== form.confirmPassword) {
    message.warning($t('core.accountSetup.passwordMismatch'));
    return;
  }
  const info = userStore.userInfo;
  const username = info?.username ?? '';
  const tenantId = (info as undefined | { tenantId?: string })?.tenantId ?? 'default';
  submitting.value = true;
  try {
    await changeCurrentUserPasswordApi({
      newPassword: form.newPassword,
      oldPassword: currentPassword,
    });
  } catch {
    // 规则不满足、与最近用过的密码相同等原因由请求层提示，留在这一步重新输入。
    submitting.value = false;
    return;
  }
  // 改密后所有旧会话失效：用新密码重新登录，接着完成后面的设置或进入首页。
  try {
    const result = await authStore.authLogin(
      { password: form.newPassword, tenantId, username },
      finish,
    );
    if (result.mfaTicket) {
      await reloginManually();
      return;
    }
    // 重新登录后没有别的设置时已经进入首页；还要绑定二次验证时接着做。
    if (!finished) {
      await continueSetup();
    }
  } catch {
    await reloginManually();
  } finally {
    form.currentPassword = '';
    form.newPassword = '';
    form.confirmPassword = '';
    submitting.value = false;
  }
}

/** 新密码已经生效，但没法自动登录（账号开了二次验证、要图形验证码等）：回登录页用新密码登录。 */
async function reloginManually() {
  message.info($t('core.accountSetup.reloginRequired'));
  await authStore.logout(true);
}

function onMfaEnabled() {
  mfaBound.value = true;
  if (userStore.userInfo) {
    userStore.setUserInfo({ ...userStore.userInfo, mfaSetupRequired: false });
  }
}

onMounted(async () => {
  if (!accessStore.browserSession) {
    await router.replace(LOGIN_PATH);
    return;
  }
  knownPassword.value = authStore.takePendingPassword();
  try {
    await authStore.fetchUserInfo();
  } catch {
    return;
  }
  await continueSetup();
});
</script>

<template>
  <div>
    <div class="mb-7 sm:mx-auto sm:w-full sm:max-w-md">
      <h2 class="text-foreground mb-3 text-3xl font-bold leading-9 tracking-tight lg:text-4xl">
        {{ step === 'mfa' ? $t('core.accountSetup.mfaTitle') : passwordNotice.title }}
      </h2>
      <p class="text-muted-foreground lg:text-md text-sm">
        {{ $t('core.accountSetup.subtitle') }}
      </p>
    </div>

    <a-spin v-if="step === 'loading'" class="w-full" />

    <template v-else-if="step === 'password'">
      <a-alert
        class="mb-4"
        data-test="setup-password-notice"
        show-icon
        type="warning"
        :message="passwordNotice.description"
      />
      <a-form layout="vertical" @submit.prevent>
        <a-form-item
          v-if="!knownPassword"
          :label="$t('core.accountSetup.currentPassword')"
          required
        >
          <a-input-password
            v-model:value="form.currentPassword"
            autocomplete="current-password"
            data-test="setup-current-password"
          />
        </a-form-item>
        <a-form-item :label="$t('core.accountSetup.newPassword')" required>
          <a-input-password
            v-model:value="form.newPassword"
            autocomplete="new-password"
            data-test="setup-new-password"
          />
        </a-form-item>
        <a-form-item :label="$t('core.accountSetup.confirmPassword')" required>
          <a-input-password
            v-model:value="form.confirmPassword"
            autocomplete="new-password"
            data-test="setup-confirm-password"
            @press-enter="submitPassword"
          />
        </a-form-item>
        <a-button
          block
          data-test="setup-submit-password"
          html-type="submit"
          type="primary"
          :loading="submitting"
          @click="submitPassword"
        >
          {{ $t('core.accountSetup.submitPassword') }}
        </a-button>
      </a-form>
    </template>

    <template v-else-if="step === 'mfa'">
      <a-alert
        class="mb-4"
        data-test="setup-mfa-notice"
        show-icon
        type="warning"
        :message="$t('core.accountSetup.mfaDesc')"
      />
      <MfaSetupFlow auto-start :cancellable="false" @done="finish" @enabled="onMfaEnabled" />
    </template>

    <div class="mt-6 text-center">
      <a-button size="small" type="link" data-test="setup-sign-out" @click="authStore.logout()">
        {{ $t('core.accountSetup.signOut') }}
      </a-button>
    </div>
  </div>
</template>
