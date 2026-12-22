import type { DeveloperProfile, DeveloperUsage } from '../../api';

import { computed, onBeforeUnmount, ref, watch } from 'vue';

import { getDeveloperProfileApi } from '../../api';
import { copy } from '../../copy';
import { useMember } from '../../member/use-member';

const FEEDBACK_MS = 4000;
const DAY_MS = 24 * 60 * 60 * 1000;
/** 到期时间贴着最长有效期时留出的余量：浏览器时钟比服务器快这么多以内不会被拒绝。 */
const EXPIRY_CLOCK_MARGIN_MS = 5 * 60 * 1000;

export function errorText(error: unknown): string {
  return error instanceof Error && error.message ? error.message : copy.requestFailed;
}

/** 页面右上角的短暂提示。 */
export function useFeedback() {
  const text = ref('');
  const isError = ref(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  function show(message: string, error = false) {
    text.value = message;
    isError.value = error;
    clearTimeout(timer);
    timer = setTimeout(() => (text.value = ''), FEEDBACK_MS);
  }
  onBeforeUnmount(() => clearTimeout(timer));
  return { isError, show, text };
}

/**
 * 当前会员的开发者资料。没登录时 profile 为空、signedIn 为 false；开发者中心没开放等错误放在 error。
 * 换了会员（登录、退出）时重新读取。
 */
export function useDeveloperProfile() {
  const member = useMember();
  const profile = ref<DeveloperProfile>();
  const error = ref('');
  const loading = ref(false);
  const signedIn = computed(() => Boolean(member.state.profile));
  let latest = 0;
  async function load() {
    const current = ++latest;
    profile.value = undefined;
    error.value = '';
    if (!signedIn.value) return;
    loading.value = true;
    try {
      const result = await getDeveloperProfileApi();
      if (current === latest) profile.value = result;
    } catch (error_) {
      if (current === latest) error.value = errorText(error_);
    } finally {
      if (current === latest) loading.value = false;
    }
  }
  watch(() => member.state.profile?.userId, load, { immediate: true });
  /** 同意的是当前版本的开发者协议：协议改过后要重新同意才能签发 Token。 */
  const agreementCurrent = computed(
    () =>
      Boolean(profile.value?.exists) &&
      profile.value?.agreementVersion === profile.value?.currentAgreementVersion,
  );
  return { agreementCurrent, error, load, loading, profile, signedIn };
}

function localDate(date: Date): string {
  const pad = (part: number) => String(part).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

/** Token 到期日可选范围（浏览器本地日期）：明天起，最晚 maxDays 天后。 */
export function expiryDateRange(now: Date, maxDays: number): { max: string; min: string } {
  return {
    max: localDate(new Date(now.getTime() + maxDays * DAY_MS)),
    min: localDate(new Date(now.getTime() + DAY_MS)),
  };
}

/**
 * 选中的到期日在当天结束时（浏览器本地时间）到期，按 UTC 的 RFC 3339 提交。选最晚一天时，当天结束已超过最长有效期
 * （从现在起 maxDays 天），改为到上限为止；再留一点余量，浏览器时钟比服务器快一点时也不会被拒绝。
 */
export function expiryFromDate(date: string, now: Date, maxDays: number): string {
  const endOfDay = new Date(`${date}T23:59:59`).getTime();
  const latest = now.getTime() + maxDays * DAY_MS - EXPIRY_CLOCK_MARGIN_MS;
  return new Date(Math.min(endOfDay, latest)).toISOString();
}

/** 用量按 UTC 日期统计：从今天（UTC）往前数 days 天，含今天。 */
export function usageRange(now: Date, days: number): { from: string; to: string } {
  const day = (time: number) => new Date(time).toISOString().slice(0, 10);
  return { from: day(now.getTime() - (days - 1) * DAY_MS), to: day(now.getTime()) };
}

export function usageTotals(rows: DeveloperUsage[]) {
  const totals = { denied: 0, error: 0, limited: 0, ok: 0, total: 0 };
  for (const row of rows) {
    totals.total += row.total;
    totals.ok += row.ok;
    totals.denied += row.denied;
    totals.limited += row.limited;
    totals.error += row.error;
  }
  return totals;
}

/** 每行一个 IP 或网段，去掉空行和首尾空格。 */
export function parseAllowlist(text: string): string[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean);
}
