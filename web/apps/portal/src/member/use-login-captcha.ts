import { reactive, ref } from 'vue';

import { ApiError, CAPTCHA_REQUIRED_CODE, getCaptchaApi } from '../api';

/** 一张图形验证码：提交一次就作废，每次提交后都要换一张，点击图片也可以换。 */
export function useImageCaptcha() {
  const captcha = reactive({ answer: '', id: '', image: '', loading: false });

  async function refresh(): Promise<void> {
    if (captcha.loading) return;
    captcha.loading = true;
    captcha.answer = '';
    try {
      const result = await getCaptchaApi();
      captcha.id = result.captchaId;
      captcha.image = result.image;
    } catch {
      // 获取失败（如限流）时清空旧图，点击图片区域可以重试；提交时服务端仍会提示需要验证码。
      captcha.id = '';
      captcha.image = '';
    } finally {
      captcha.loading = false;
    }
  }

  /** 随请求提交的验证码，答案去掉首尾空格。 */
  function params(): { captchaAnswer: string; captchaId: string } {
    return { captchaAnswer: captcha.answer.trim(), captchaId: captcha.id };
  }

  return { captcha, params, refresh };
}

/**
 * 会员密码登录的图形验证码：服务端在同一 IP 失败较多后要求验证码，收到 captcha_required 才显示；
 * 验证码提交一次就作废，所以显示着时每次登录失败都换一张，点击图片也可以换。
 */
export function useLoginCaptcha() {
  const image = useImageCaptcha();
  const required = ref(false);

  /** 登录失败后调用：服务端要求验证码时显示，显示着时换一张。 */
  async function handleLoginFailure(error: unknown): Promise<void> {
    if (error instanceof ApiError && error.code === CAPTCHA_REQUIRED_CODE) {
      required.value = true;
    }
    if (required.value) {
      await image.refresh();
    }
  }

  /** 随登录请求提交的验证码；没有显示验证码时不提交。 */
  function params(): { captchaAnswer?: string; captchaId?: string } {
    return required.value ? image.params() : {};
  }

  return { captcha: image.captcha, handleLoginFailure, params, refresh: image.refresh, required };
}
