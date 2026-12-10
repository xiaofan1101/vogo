import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from './api';
import { authCopy, authError } from './auth-copy';

describe('authError', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  // 接口报错的提示由服务端按浏览器语言翻译好，原样显示。
  it('shows the message the server translated for an API error', () => {
    const message = 'Enter a complete phone number with a supported country code.';

    expect(authError(new ApiError(message, 400, 20_002, 'member_auth.invalid_phone_number'))).toBe(
      message,
    );
  });

  it('translates the conditions the page detects itself', () => {
    vi.stubGlobal('navigator', { language: 'zh-CN' });

    expect(authError(new Error('legal_consent_required'))).toBe(
      '请先阅读并同意《用户协议》《隐私政策》。',
    );
  });

  it('falls back to the generic failure text for unknown codes', () => {
    vi.stubGlobal('navigator', { language: 'zh-CN' });

    expect(authError(new Error('some_unknown_code'))).toBe(authCopy.failed);
  });
});
