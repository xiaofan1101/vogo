<script lang="ts" setup>
import type { AuthApi } from '#/api/core/auth';

import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { LOGIN_PATH } from '@vben/constants';

import { message } from 'ant-design-vue';

import {
  getPasswordResetOptionsApi,
  resetPasswordByCodeApi,
  sendPasswordResetCodeApi,
} from '#/api/core/auth';
import { getTenantPublicConfigApi } from '#/api/core/tenant';
import { $t } from '#/locales';

import ImageCaptchaInput from './image-captcha-input.vue';
import { useImageCaptcha } from './login-captcha';

defineOptions({ name: 'ForgetPassword' });

/** 后端未返回等待时长时，按服务端的 60 秒发送间隔倒计时。 */
const DEFAULT_RETRY_SECONDS = 60;
const CODE_PATTERN = /^\d{6}$/;

const router = useRouter();
const tenantId = ref('default');
const options = ref<AuthApi.PasswordResetOptions>({ email: false, sms: false });
const optionsLoaded = ref(false);
const sending = ref(false);
const submitting = ref(false);
const codeSent = ref(false);
const entry = ref<'existing' | 'invitation' | 'send'>('send');
const countdown = ref(0);
let timer: ReturnType<typeof setInterval> | undefined;
/** 每次发送验证码都要先填图形验证码：每次发送都可能产生一封邮件或一条付费短信。 */
const captcha = useImageCaptcha();

const form = reactive({
  captchaAnswer: '',
  channel: 'email' as AuthApi.PasswordResetChannel,
  code: '',
  confirmPassword: '',
  newPassword: '',
  username: '',
});

const channelOptions = computed(() =>
  (['email', 'sms'] as const)
    .filter((channel) => options.value[channel])
    .map((channel) => ({ label: $t(`core.forgetPassword.${channel}`), value: channel })),
);
const available = computed(() => channelOptions.value.length > 0);
/** 倒计时结束才能再发，图形验证码也只在能发送时显示，显示时取一张新的。 */
const showCaptcha = computed(() => available.value && countdown.value === 0);
const canSend = computed(
  () =>
    showCaptcha.value &&
    form.username.trim() !== '' &&
    captcha.captchaId.value !== '' &&
    form.captchaAnswer.trim() !== '' &&
    !sending.value,
);
const passwordMismatch = computed(
  () => form.confirmPassword !== '' && form.confirmPassword !== form.newPassword,
);
const canSubmit = computed(
  () =>
    (codeSent.value || entry.value !== 'send') &&
    form.username.trim() !== '' &&
    CODE_PATTERN.test(form.code) &&
    form.newPassword !== '' &&
    form.confirmPassword === form.newPassword,
);

function startCountdown(seconds: number) {
  countdown.value = seconds;
  clearInterval(timer);
  timer = setInterval(() => {
    countdown.value = Math.max(0, countdown.value - 1);
    if (countdown.value === 0) clearInterval(timer);
  }, 1000);
}

async function handleSend() {
  if (!canSend.value) return;
  sending.value = true;
  try {
    const result = await sendPasswordResetCodeApi({
      captchaAnswer: form.captchaAnswer.trim(),
      captchaId: captcha.captchaId.value,
      channel: form.channel,
      tenantId: tenantId.value,
      username: form.username.trim(),
    });
    codeSent.value = true;
    startCountdown(result.retryAfterSeconds || DEFAULT_RETRY_SECONDS);
  } catch {
    // 请求层已提示错误（例如图形验证码错误、发送过于频繁），保留表单让用户换一张验证码重试。
    await captcha.refresh();
  } finally {
    // 提交过的图形验证码已作废，无论成败都清空答案。
    form.captchaAnswer = '';
    sending.value = false;
  }
}

async function handleSubmit() {
  if (!canSubmit.value || submitting.value) return;
  submitting.value = true;
  try {
    await resetPasswordByCodeApi({
      ...(entry.value === 'invitation' ? { invitation: true } : {}),
      code: form.code,
      newPassword: form.newPassword,
      tenantId: tenantId.value,
      username: form.username.trim(),
    });
    message.success($t('core.forgetPassword.success'));
    await router.replace(LOGIN_PATH);
  } catch {
    // 请求层已提示错误（验证码错误或密码不符合规则），保留输入便于修改。
  } finally {
    submitting.value = false;
  }
}

function backToLogin() {
  void router.push(LOGIN_PATH);
}

onMounted(async () => {
  try {
    const config = await getTenantPublicConfigApi({ host: window.location.host });
    tenantId.value = config.tenantId || 'default';
  } catch {
    tenantId.value = 'default';
  }
  try {
    options.value = await getPasswordResetOptionsApi(tenantId.value);
    const first = channelOptions.value[0];
    if (first) form.channel = first.value;
  } catch {
    options.value = { email: false, sms: false };
  } finally {
    optionsLoaded.value = true;
  }
});

watch(showCaptcha, (visible) => {
  if (visible) void captcha.refresh();
});

onBeforeUnmount(() => clearInterval(timer));
</script>

<template>
  <div>
    <div class="mb-7 sm:mx-auto sm:w-full sm:max-w-md">
      <h2 class="text-foreground mb-3 text-3xl font-bold leading-9 tracking-tight lg:text-4xl">
        {{ $t('core.forgetPassword.title') }}
      </h2>
      <p class="text-muted-foreground lg:text-md text-sm">
        {{ $t('core.forgetPassword.subtitle') }}
      </p>
    </div>
    <a-alert
      v-if="optionsLoaded && !available"
      class="mb-4"
      data-test="reset-unavailable"
      show-icon
      type="warning"
      :message="$t('core.forgetPassword.unavailable')"
    />
    <a-form layout="vertical" @submit.prevent>
      <a-form-item :label="$t('core.forgetPassword.account')" required>
        <a-input
          v-model:value="form.username"
          autocomplete="username"
          data-test="reset-username"
          :disabled="!available || codeSent"
          :maxlength="64"
          :placeholder="$t('core.forgetPassword.accountPlaceholder')"
        />
      </a-form-item>
      <a-form-item v-if="available && !codeSent">
        <a-radio-group v-model:value="entry" @change="form.code = ''">
          <a-radio-button value="send">{{ $t('core.forgetPassword.sendCode') }}</a-radio-button>
          <a-radio-button value="existing">{{ $t('security.existing') }}</a-radio-button>
          <a-radio-button v-if="options.email" value="invitation">{{
            $t('security.activation')
          }}</a-radio-button>
        </a-radio-group></a-form-item
      >
      <a-form-item
        v-if="available && entry === 'send'"
        :label="$t('core.forgetPassword.channel')"
        required
      >
        <a-radio-group
          v-model:value="form.channel"
          data-test="reset-channel"
          :disabled="codeSent"
          :options="channelOptions"
        />
      </a-form-item>
      <a-form-item
        v-if="showCaptcha && entry === 'send'"
        :label="$t('core.login.captcha')"
        required
      >
        <ImageCaptchaInput
          v-model="form.captchaAnswer"
          data-test="reset-captcha"
          :image="captcha.image.value"
          :loading="captcha.loading.value"
          :placeholder="$t('core.login.captchaPlaceholder')"
          :refresh-label="$t('core.login.captchaRefresh')"
          @refresh="captcha.refresh()"
        />
      </a-form-item>
      <a-button
        block
        v-if="entry === 'send'"
        data-test="reset-send"
        size="large"
        :disabled="!canSend"
        :loading="sending"
        :type="codeSent ? 'default' : 'primary'"
        @click="handleSend"
      >
        {{
          countdown > 0
            ? $t('core.forgetPassword.resendIn', { seconds: countdown })
            : codeSent
              ? $t('core.forgetPassword.resend')
              : $t('core.forgetPassword.sendCode')
        }}
      </a-button>
      <template v-if="codeSent || entry !== 'send'">
        <a-alert
          class="my-4"
          data-test="reset-sent"
          show-icon
          type="info"
          v-if="codeSent"
          :description="$t('core.forgetPassword.codeTip')"
          :message="$t('core.forgetPassword.sent')"
        />
        <a-form-item :label="$t('core.forgetPassword.code')" required>
          <a-input
            v-model:value="form.code"
            autocomplete="one-time-code"
            data-test="reset-code"
            inputmode="numeric"
            :maxlength="6"
            :placeholder="$t('core.forgetPassword.codePlaceholder')"
          />
        </a-form-item>
        <a-form-item :label="$t('core.forgetPassword.newPassword')" required>
          <a-input-password
            v-model:value="form.newPassword"
            autocomplete="new-password"
            data-test="reset-password"
            :maxlength="128"
            :placeholder="$t('core.forgetPassword.newPasswordPlaceholder')"
          />
        </a-form-item>
        <a-form-item
          :help="passwordMismatch ? $t('core.forgetPassword.passwordMismatch') : undefined"
          :label="$t('core.forgetPassword.confirmPassword')"
          required
          :validate-status="passwordMismatch ? 'error' : undefined"
        >
          <a-input-password
            v-model:value="form.confirmPassword"
            autocomplete="new-password"
            data-test="reset-confirm"
            :maxlength="128"
            :placeholder="$t('core.forgetPassword.confirmPasswordPlaceholder')"
          />
        </a-form-item>
        <a-button
          block
          data-test="reset-submit"
          size="large"
          type="primary"
          :disabled="!canSubmit"
          :loading="submitting"
          @click="handleSubmit"
        >
          {{ $t('core.forgetPassword.submit') }}
        </a-button>
      </template>
    </a-form>
    <div class="mt-4 text-center">
      <a-button data-test="reset-back" type="link" @click="backToLogin">
        {{ $t('core.forgetPassword.backToLogin') }}
      </a-button>
    </div>
  </div>
</template>
