<script lang="ts" setup>
import type { PasswordForgotChannel, PasswordForgotOptions, PasswordForgotTarget } from '../api';

import { computed, onUnmounted, reactive, ref, watch } from 'vue';

import { resetForgottenPasswordApi, sendPasswordForgotCodeApi } from '../api';
import { authError, authCopy as t } from '../auth-copy';
import { useImageCaptcha } from '../member/use-login-captcha';
import ImageCaptchaField from './ImageCaptchaField.vue';

defineOptions({ name: 'MemberPasswordForgot' });

const props = defineProps<{ allowedPrefixes: string[]; options: PasswordForgotOptions }>();
const emit = defineEmits<{ reset: [] }>();

/** 后端未返回等待时长时，按服务端 60 秒的发送间隔倒计时。 */
const DEFAULT_RETRY_SECONDS = 60;
const CODE_PATTERN = /^\d{6}$/;
const TICK_MS = 1000;

const open = ref(false);
const busy = ref(false);
const sent = ref(false);
const entry = ref<'existing' | 'invitation' | 'send'>('send');
const note = ref('');
const remaining = ref(0);
const emptyForm = () => ({
  code: '',
  confirmPassword: '',
  newPassword: '',
  phone: '',
  username: '',
});
const form = reactive(emptyForm());
const channel = ref<PasswordForgotChannel>('sms');
let ticker: number | undefined;
/** 每次发送验证码都要先填图形验证码：每次发送都可能产生一条付费短信或一封邮件。 */
const { captcha, params: captchaParams, refresh: refreshCaptcha } = useImageCaptcha();

const channels = computed(() => (['sms', 'email'] as const).filter((item) => props.options[item]));
const identifier = computed(() => (channel.value === 'sms' ? form.phone : form.username).trim());
/** 倒计时结束才能再发，图形验证码也只在能发送时显示，显示时取一张新的。 */
const showCaptcha = computed(() => open.value && entry.value === 'send' && remaining.value === 0);
const canSend = computed(
  () =>
    !busy.value &&
    showCaptcha.value &&
    identifier.value !== '' &&
    captcha.id !== '' &&
    captcha.answer.trim() !== '',
);
const mismatch = computed(
  () => form.confirmPassword !== '' && form.confirmPassword !== form.newPassword,
);
const canSubmit = computed(
  () =>
    !busy.value &&
    identifier.value !== '' &&
    CODE_PATTERN.test(form.code) &&
    form.newPassword !== '' &&
    form.confirmPassword === form.newPassword,
);

function target(): PasswordForgotTarget {
  return channel.value === 'sms'
    ? { channel: 'sms', phone: identifier.value }
    : { channel: 'email', username: identifier.value };
}

function stopTicker() {
  if (ticker !== undefined) {
    window.clearInterval(ticker);
    ticker = undefined;
  }
}

function startCountdown(seconds: number) {
  stopTicker();
  remaining.value = seconds;
  ticker = window.setInterval(() => {
    remaining.value = Math.max(0, remaining.value - 1);
    if (remaining.value === 0) stopTicker();
  }, TICK_MS);
}

function start() {
  entry.value = 'send';
  channel.value = channels.value[0] || 'sms';
  open.value = true;
}

// 关闭或完成后清掉手机号、账号、验证码和密码，不留在页面状态里。
function close() {
  stopTicker();
  Object.assign(form, emptyForm());
  open.value = false;
  sent.value = false;
  note.value = '';
  remaining.value = 0;
}

async function run(work: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  note.value = '';
  try {
    await work();
  } catch (error) {
    note.value = authError(error);
  } finally {
    busy.value = false;
  }
}

function send() {
  if (!canSend.value) return;
  return run(async () => {
    let succeeded = false;
    try {
      const result = await sendPasswordForgotCodeApi({ ...target(), ...captchaParams() });
      succeeded = true;
      sent.value = true;
      form.code = '';
      startCountdown(result.retryAfterSeconds || DEFAULT_RETRY_SECONDS);
    } finally {
      // 提交过的图形验证码已作废：失败时马上换一张；成功时等倒计时结束再显示新的。
      captcha.answer = '';
      if (!succeeded) void refreshCaptcha();
    }
  });
}

function submit() {
  if (!canSubmit.value) return;
  return run(async () => {
    try {
      await resetForgottenPasswordApi({
        ...target(),
        ...(entry.value === 'invitation' ? { invitation: true } : {}),
        code: form.code,
        newPassword: form.newPassword,
      });
    } finally {
      // 新密码只用于这一次请求；失败时让会员重新输入。
      form.newPassword = '';
      form.confirmPassword = '';
    }
    close();
    emit('reset');
  });
}

watch(showCaptcha, (visible) => {
  if (visible) void refreshCaptcha();
});

onUnmounted(stopTicker);
</script>

<template>
  <div class="forgot-form">
    <button v-if="!open" class="forgot-entry" type="button" @click="start">
      {{ t.forgot }}
    </button>
    <template v-else>
      <h4>{{ t.forgot }}</h4>
      <p class="forgot-muted">{{ t.forgotHint }}</p>
      <p v-if="note" role="alert">{{ note }}</p>
      <fieldset v-if="!sent" :disabled="busy">
        <label
          v-for="kind in ['send', 'existing', 'invitation'] as const"
          v-show="kind !== 'invitation' || options.email"
          :key="kind"
          class="forgot-choice"
        >
          <input
            v-model="entry"
            name="forgot-entry"
            type="radio"
            :value="kind"
            @change="
              form.code = '';
              if (kind === 'invitation') channel = 'email';
            "
          />
          <span>{{
            kind === 'send' ? t.send : kind === 'existing' ? t.existing : t.activation
          }}</span>
        </label>
      </fieldset>
      <fieldset v-if="channels.length > 1 && entry !== 'invitation'" :disabled="sent || busy">
        <legend>{{ t.forgotChannel }}</legend>
        <label v-for="item in channels" :key="item" class="forgot-choice">
          <input v-model="channel" name="forgot-channel" type="radio" :value="item" />
          <span>{{ item === 'sms' ? t.forgotSms : t.forgotEmail }}</span>
        </label>
      </fieldset>
      <label v-if="channel === 'sms'"
        >{{ t.phone
        }}<input
          v-model="form.phone"
          autocomplete="tel"
          maxlength="32"
          :disabled="sent || busy"
          :placeholder="`${allowedPrefixes[0] || '+86'} …`"
          type="tel"
      /></label>
      <label v-else
        >{{ t.forgotAccount
        }}<input
          v-model="form.username"
          autocomplete="username"
          maxlength="100"
          :disabled="sent || busy"
      /></label>
      <ImageCaptchaField
        v-if="showCaptcha"
        v-model="captcha.answer"
        class="forgot-captcha"
        :image="captcha.image"
        :loading="captcha.loading"
        @refresh="refreshCaptcha"
      />
      <button
        v-if="entry === 'send'"
        class="forgot-send"
        :disabled="!canSend"
        type="button"
        @click="send"
      >
        {{ remaining > 0 ? `${remaining} ${t.cooldown}` : t.send }}
      </button>
      <form v-if="sent || entry !== 'send'" @submit.prevent="submit">
        <p v-if="sent" role="status">{{ t.forgotSent }}</p>
        <p class="forgot-muted">{{ t.forgotCodeTip }}</p>
        <label
          >{{ t.code
          }}<input
            v-model="form.code"
            autocomplete="one-time-code"
            inputmode="numeric"
            maxlength="6"
            pattern="[0-9]{6}"
            required
        /></label>
        <label
          >{{ t.newPassword
          }}<input
            v-model="form.newPassword"
            autocomplete="new-password"
            maxlength="128"
            required
            type="password"
        /></label>
        <label
          >{{ t.confirmPassword
          }}<input
            v-model="form.confirmPassword"
            autocomplete="new-password"
            maxlength="128"
            required
            type="password"
        /></label>
        <small v-if="mismatch" class="forgot-error">{{ t.passwordMismatch }}</small>
        <button class="forgot-submit" :disabled="!canSubmit">{{ t.forgotSubmit }}</button>
      </form>
      <button class="forgot-cancel" type="button" @click="close">{{ t.cancel }}</button>
    </template>
  </div>
</template>

<style scoped>
.forgot-form {
  padding-top: 12px;
  margin-top: 20px;
  border-top: 1px solid #dce3ef;
}

.forgot-form h4 {
  margin: 0 0 8px;
}

.forgot-form form {
  max-width: 420px;
}

.forgot-form fieldset {
  padding: 0;
  margin: 12px 0;
  border: 0;
}

.forgot-form label {
  display: grid;
  gap: 7px;
  margin: 12px 0;
}

.forgot-form label.forgot-choice {
  display: inline-flex;
  gap: 6px;
  align-items: center;
  margin-block: 6px;
  margin-inline: 0 16px;
}

.forgot-form input:not([type='radio']) {
  max-width: 100%;
  padding: 11px;
  font: inherit;
  background: white;
  border: 1px solid #c8d5eb;
  border-radius: 8px;
}

/* 图形验证码输入框在子组件里，作用域样式要用 :deep 才能套上和其他输入框一样的外观。 */
.forgot-captcha {
  max-width: 420px;
  margin: 12px 0;
}

.forgot-captcha :deep(input) {
  flex: 1;
  min-width: 0;
  padding: 11px;
  font: inherit;
  background: white;
  border: 1px solid #c8d5eb;
  border-radius: 8px;
}

.forgot-form button {
  padding: 10px 16px;
  margin-block: 6px;
  margin-inline: 0 6px;
  font: inherit;
  cursor: pointer;
  background: white;
  border: 1px solid #c8d5eb;
  border-radius: 9px;
}

.forgot-form button.forgot-entry {
  padding: 0;
  margin: 0;
  color: #24417a;
  text-decoration: underline;
  background: none;
  border: 0;
}

.forgot-form button:disabled {
  cursor: default;
  opacity: 0.5;
}

.forgot-muted {
  color: #617087;
}

.forgot-error,
.forgot-form [role='alert'] {
  color: #b42318;
  overflow-wrap: anywhere;
}

.forgot-form [role='status'] {
  color: #24417a;
}
</style>
