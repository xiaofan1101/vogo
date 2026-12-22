import type { AuthApi } from '#/api/core/auth';

import { ref } from 'vue';

import { getCaptchaApi } from '#/api/core/auth';
import { responseErrorCode } from '#/utils/response-error-code';

/** 失败较多后要求图形验证码但没有提交（captcha_required）。 */
export const CAPTCHA_REQUIRED_CODE = 30_006;
/** 图形验证码错误或已失效（captcha_invalid）。 */
export const CAPTCHA_INVALID_CODE = 30_007;
/** 二次验证票据无效、过期或次数用完，要回到输入密码。 */
export const MFA_TICKET_INVALID_CODE = 30_008;

/** 一张图形验证码：提交一次就作废，每次提交后都要换一张。 */
export function useImageCaptcha(fetchCaptcha: () => Promise<AuthApi.Captcha> = getCaptchaApi) {
  const captchaId = ref('');
  const image = ref('');
  const loading = ref(false);

  async function refresh() {
    if (loading.value) return;
    loading.value = true;
    try {
      const captcha = await fetchCaptcha();
      captchaId.value = captcha.captchaId;
      image.value = captcha.image;
    } catch {
      // 获取失败（如限流）由请求层提示；清空旧图，点击图片区域可以重试。
      captchaId.value = '';
      image.value = '';
    } finally {
      loading.value = false;
    }
  }

  return { captchaId, image, loading, refresh };
}

/**
 * 登录页的图形验证码：服务端在失败较多后要求验证码，前端收到 captcha_required 才显示；
 * 验证码提交一次就作废，所以显示着时每次登录失败都换一张。
 */
export function useLoginCaptcha(fetchCaptcha: () => Promise<AuthApi.Captcha> = getCaptchaApi) {
  const required = ref(false);
  const { captchaId, image, loading, refresh } = useImageCaptcha(fetchCaptcha);

  /** 登录失败后调用：需要验证码时显示并换一张。返回是否显示着验证码。 */
  async function handleLoginFailure(error: unknown): Promise<boolean> {
    if (responseErrorCode(error) === CAPTCHA_REQUIRED_CODE) {
      required.value = true;
    }
    if (required.value) {
      await refresh();
    }
    return required.value;
  }

  /** 租户要求每次都填验证码时，登录页一打开就显示并取一张。 */
  async function requireUpfront(): Promise<void> {
    required.value = true;
    await refresh();
  }

  /** 随登录请求提交的验证码 ID；没有显示验证码时不提交。 */
  function captchaParams(
    answer: unknown,
  ): Pick<AuthApi.LoginParams, 'captchaAnswer' | 'captchaId'> {
    if (!required.value) return {};
    return {
      captchaAnswer: typeof answer === 'string' ? answer.trim() : '',
      captchaId: captchaId.value,
    };
  }

  return {
    captchaId,
    captchaParams,
    handleLoginFailure,
    image,
    loading,
    refresh,
    required,
    requireUpfront,
  };
}
