import { ApiError } from './api';
import { messages } from './messages';

// 页面自己判断出的情况（没勾选协议、二次验证票据失效后回到第一步）的提示放在 errors 下；接口报错由服务端按浏览器语言翻译好。
const { errors: localErrors, ...auth } = messages.auth;

/** 登录与账号安全文字，按浏览器语言加载（文字在 locales/<语言>.json 的 auth 下）。 */
export const authCopy = auth;
export const providerNames: Record<string, string> = {
  wechat_open: '微信 · WeChat',
  wechat_mp: '微信 · WeChat',
  qq: 'QQ',
  douyin: '抖音 · Douyin',
  alipay: '支付宝 · Alipay',
  github: 'GitHub',
  google: 'Google',
  apple: 'Apple',
};

export function authError(error: unknown): string {
  if (error instanceof ApiError) return error.message || authCopy.failed;
  const text = error instanceof Error ? error.message : '';
  if (Object.hasOwn(localErrors, text)) return localErrors[text as keyof typeof localErrors];
  return /^[a-z_]+$/.test(text) || !text ? authCopy.failed : text;
}
