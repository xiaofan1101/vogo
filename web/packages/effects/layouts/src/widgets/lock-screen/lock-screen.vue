<script setup lang="ts">
import type { LockScreenBackground } from './types';

import { computed, nextTick, onMounted, ref, watch } from 'vue';

import { ArrowRight, LoaderCircle, LockKeyhole } from '@vben/icons';
import { $t, useI18n } from '@vben/locales';
import { preferences } from '@vben/preferences';
import { useAccessStore, useUserStore } from '@vben/stores';

import { useScrollLock } from '@vben-core/composables';
import { VbenAvatar } from '@vben-core/shadcn-ui';

import { useDateFormat, useIntervalFn, useNow } from '@vueuse/core';

import { playOrder } from './slideshow';

interface Props {
  avatar?: string;
  /** 锁屏背景；不传时用主题色渐变。 */
  background?: LockScreenBackground;
  /** 由应用提供：请服务端核对当前账号的登录密码，密码不对时抛出错误。 */
  unlock: (password: string) => Promise<void>;
}

type DayPeriod = 'afternoon' | 'evening' | 'morning' | 'noon';

defineOptions({
  name: 'LockScreen',
});

const props = withDefaults(defineProps<Props>(), {
  avatar: '',
  background: undefined,
});

defineEmits<{ toLogin: [] }>();

const CLOCK_TICK_MS = 1000;
const SECONDS_PER_MINUTE = 60;
const MS_PER_MINUTE = 60_000;
const MINUTES_PER_HOUR = 60;
const MS_PER_SECOND = 1000;
const DEFAULT_INTERVAL_SECONDS = 30;
const COLOR_PATTERN = /^#[0-9a-f]{6}$/i;
/** 问候语分段：取开始小时不晚于当前小时的最后一段，凌晨 0–4 点沿用「晚上」。 */
const DAY_PERIODS: ReadonlyArray<{ from: number; period: DayPeriod }> = [
  { from: 5, period: 'morning' },
  { from: 12, period: 'noon' },
  { from: 14, period: 'afternoon' },
  { from: 18, period: 'evening' },
];

const { locale } = useI18n();
const accessStore = useAccessStore();
const userStore = useUserStore();

const now = useNow({
  scheduler: (callback) => useIntervalFn(callback, CLOCK_TICK_MS),
});
const clock = useDateFormat(now, 'HH:mm');
const clockDateTime = useDateFormat(now, 'YYYY-MM-DDTHH:mm');
const date = computed(() =>
  new Intl.DateTimeFormat(locale.value, { dateStyle: 'full' }).format(
    now.value,
  ),
);
const seconds = computed(() => now.value.getSeconds());
/** 秒进度条：第 59 秒走满，整分时归零且不做过渡，避免倒着动画。 */
const secondProgress = computed(() => (seconds.value + 1) / SECONDS_PER_MINUTE);

const displayName = computed(
  () => userStore.userInfo?.realName || userStore.userInfo?.username || '',
);
const greeting = computed(() => {
  if (!displayName.value) return '';
  const hour = now.value.getHours();
  const period =
    DAY_PERIODS.findLast(({ from }) => from <= hour)?.period ?? 'evening';
  return $t(`ui.widgets.lockScreen.greeting.${period}`, {
    name: displayName.value,
  });
});
const lockedFor = computed(() => {
  const { lockedAt } = accessStore;
  if (!lockedAt) return '';
  const minutes = Math.max(
    0,
    Math.floor((now.value.getTime() - lockedAt) / MS_PER_MINUTE),
  );
  if (minutes < 1) return $t('ui.widgets.lockScreen.lockedJustNow');
  if (minutes < MINUTES_PER_HOUR) {
    return $t('ui.widgets.lockScreen.lockedMinutes', { minutes });
  }
  return $t('ui.widgets.lockScreen.lockedHours', {
    hours: Math.floor(minutes / MINUTES_PER_HOUR),
    minutes: minutes % MINUTES_PER_HOUR,
  });
});
const showBrand = computed(
  () => preferences.logo.enable && !!preferences.logo.source,
);

/** 自选颜色替换渐变里的主题色；颜色不合法时仍用主题色。 */
const rootStyle = computed(() => {
  const { mode, color } = props.background ?? {};
  return mode === 'color' && color && COLOR_PATTERN.test(color)
    ? { '--lock-tint': color }
    : {};
});

const images = computed(() =>
  props.background?.mode === 'gallery' ? (props.background.images ?? []) : [],
);
const imageIds = computed(() =>
  images.value.map((image) => image.id).join(','),
);
const order = ref<number[]>([]);
const position = ref(0);
const currentImage = computed(
  () => images.value[order.value[position.value] ?? 0],
);
const playing = computed(
  () => images.value.length > 1 && props.background?.playMode !== 'fixed',
);

// 只有图片组合变化才重排；同一批图片换了新地址时保持当前这张。
watch(
  imageIds,
  () => {
    order.value = playOrder(images.value.length, props.background?.playMode);
    position.value = 0;
  },
  { immediate: true },
);

function showNextImage() {
  if (images.value.length < 2) return;
  const next = position.value + 1;
  if (next < order.value.length) {
    position.value = next;
    return;
  }
  order.value = playOrder(
    images.value.length,
    props.background?.playMode,
    order.value.at(-1),
  );
  position.value = 0;
}

const slideshow = useIntervalFn(
  showNextImage,
  () =>
    (props.background?.intervalSeconds || DEFAULT_INTERVAL_SECONDS) *
    MS_PER_SECOND,
  { immediate: false },
);
watch(playing, (value) => (value ? slideshow.resume() : slideshow.pause()), {
  immediate: true,
});

// 提前加载下一张，切换时不出现空白。
watch(currentImage, () => {
  const upcoming =
    images.value[order.value[position.value + 1] ?? order.value[0] ?? 0];
  if (upcoming && upcoming !== currentImage.value)
    new Image().src = upcoming.url;
});

const password = ref('');
const errorMessage = ref('');
const unlocking = ref(false);
const passwordInput = ref<HTMLInputElement>();

async function handleSubmit() {
  if (unlocking.value) return;
  if (!password.value) {
    errorMessage.value = $t('authentication.passwordTip');
    passwordInput.value?.focus();
    return;
  }
  unlocking.value = true;
  errorMessage.value = '';
  try {
    // 具体原因（密码错误、尝试过于频繁、企业账号需重新登录）由请求层提示。
    await props.unlock(password.value);
    accessStore.unlockScreen();
  } catch {
    // 失败后清空输入，密码不留在页面上。
    password.value = '';
    errorMessage.value = $t('authentication.passwordErrorTip');
    await nextTick();
    passwordInput.value?.focus();
  } finally {
    unlocking.value = false;
  }
}

onMounted(() => {
  requestAnimationFrame(() => passwordInput.value?.focus());
});

useScrollLock();
</script>

<template>
  <div
    :aria-label="$t('ui.widgets.lockScreen.locked')"
    :style="rootStyle"
    aria-modal="true"
    class="lock-screen fixed inset-0 z-2000 overflow-y-auto text-white"
    role="dialog"
  >
    <div
      v-if="currentImage"
      aria-hidden="true"
      class="fixed inset-0 overflow-hidden"
    >
      <Transition name="lock-screen-fade">
        <img
          :key="currentImage.url"
          :src="currentImage.url"
          alt=""
          class="absolute inset-0 size-full object-cover"
          @error="showNextImage"
        />
      </Transition>
      <div class="lock-screen-scrim absolute inset-0"></div>
    </div>
    <div class="relative flex min-h-full flex-col px-6 py-6 sm:px-10 sm:py-8">
      <div
        v-if="showBrand"
        class="flex items-center gap-2.5 text-sm font-medium text-white/85"
      >
        <img
          :src="preferences.logo.source"
          alt=""
          class="size-7 object-contain"
        />
        <span>{{ preferences.app.name }}</span>
      </div>

      <div
        class="flex flex-1 flex-col items-center justify-center gap-12 py-10 text-center"
      >
        <div class="flex flex-col items-center">
          <time
            :datetime="clockDateTime"
            class="lock-screen-clock block tabular-nums"
          >
            {{ clock }}
          </time>
          <div
            aria-hidden="true"
            class="mt-3 h-0.5 w-full overflow-hidden rounded-full bg-white/20 motion-reduce:hidden"
          >
            <div
              :class="
                seconds === 0
                  ? ''
                  : 'transition-transform duration-1000 ease-linear'
              "
              :style="{ transform: `scaleX(${secondProgress})` }"
              class="h-full origin-left bg-white/90"
            ></div>
          </div>
          <p class="mt-4 text-lg text-white/80 sm:text-xl">{{ date }}</p>
        </div>

        <form
          class="flex w-full max-w-80 flex-col items-center"
          novalidate
          @submit.prevent="handleSubmit"
        >
          <VbenAvatar
            :alt="displayName"
            :src="avatar"
            class="size-18 rounded-full text-foreground ring-2 ring-white/40"
          />
          <p v-if="greeting" class="mt-4 text-xl font-semibold">
            {{ greeting }}
          </p>
          <p
            v-if="lockedFor"
            class="mt-1 flex items-center gap-1.5 text-sm text-white/75"
          >
            <LockKeyhole class="size-3.5" />
            {{ lockedFor }}
          </p>

          <div
            class="mt-6 flex w-full items-center rounded-full bg-white/15 p-1 pl-5 ring-1 ring-white/30 backdrop-blur-sm focus-within:ring-2 focus-within:ring-white/80"
          >
            <label class="sr-only" for="lock-screen-password">
              {{ $t('authentication.password') }}
            </label>
            <input
              id="lock-screen-password"
              ref="passwordInput"
              v-model="password"
              :aria-describedby="errorMessage ? 'lock-screen-error' : undefined"
              :aria-invalid="!!errorMessage"
              :placeholder="$t('ui.widgets.lockScreen.placeholder')"
              autocomplete="current-password"
              class="lock-screen-password min-w-0 flex-1 bg-transparent py-2 text-base text-white outline-none placeholder:text-white/60"
              name="password"
              type="password"
              @input="errorMessage = ''"
            />
            <button
              :aria-label="$t('ui.widgets.lockScreen.unlock')"
              :disabled="unlocking"
              class="flex size-9 shrink-0 items-center justify-center rounded-full bg-white text-primary transition-opacity hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white disabled:opacity-70"
              type="submit"
            >
              <LoaderCircle v-if="unlocking" class="size-4 animate-spin" />
              <ArrowRight v-else class="size-4" />
            </button>
          </div>
          <p
            id="lock-screen-error"
            class="mt-2 min-h-5 text-sm text-red-100"
            role="alert"
          >
            {{ errorMessage }}
          </p>

          <button
            class="mt-2 rounded px-2 py-1 text-sm text-white/80 underline-offset-4 hover:text-white hover:underline focus-visible:outline-2 focus-visible:outline-white"
            type="button"
            @click="$emit('toLogin')"
          >
            {{ $t('ui.widgets.lockScreen.backToLogin') }}
          </button>
        </form>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* 主题色（或自选颜色）铺底：整体压暗保证白字可读，时钟附近留一团较亮的光。 */
.lock-screen {
  --lock-tint: hsl(var(--primary));

  background:
    radial-gradient(
      ellipse 70% 50% at 50% 35%,
      color-mix(in oklab, var(--lock-tint) 55%, transparent),
      transparent 70%
    ),
    linear-gradient(
      160deg,
      color-mix(in oklab, var(--lock-tint) 80%, black),
      color-mix(in oklab, var(--lock-tint) 35%, black)
    );
}

/* 图片上下压暗，保证时钟和密码框上的白字看得清。 */
.lock-screen-scrim {
  background: linear-gradient(
    180deg,
    rgb(0 0 0 / 45%) 0%,
    rgb(0 0 0 / 20%) 45%,
    rgb(0 0 0 / 60%) 100%
  );
}

.lock-screen-fade-enter-active,
.lock-screen-fade-leave-active {
  transition: opacity 1.2s ease;
}

.lock-screen-fade-enter-from,
.lock-screen-fade-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .lock-screen-fade-enter-active,
  .lock-screen-fade-leave-active {
    transition: none;
  }
}

/*
 * 浏览器自动填充已保存的密码时会给输入框加浅蓝底和深色字（浏览器内置样式带 !important，
 * 无法直接覆盖）：用极长的背景过渡让底色停在透明，并把文字改回白色。
 */
.lock-screen-password:-webkit-autofill,
.lock-screen-password:autofill {
  caret-color: #fff;
  -webkit-text-fill-color: #fff;
  transition: background-color 600000s 0s;
}

.lock-screen-clock {
  font-size: clamp(5rem, 22vw, 14rem);
  font-weight: 200;
  line-height: 0.85;
  letter-spacing: -0.04em;
}
</style>
