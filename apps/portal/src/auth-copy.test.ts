import { afterEach, describe, expect, it, vi } from 'vitest';

import { authCopy, authError } from './auth-copy';

describe('authError', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('maps the server phone format error code to a specific hint', () => {
    vi.stubGlobal('navigator', { language: 'zh-CN' });

    expect(authError(new Error('invalid_phone_number'))).toBe('请输入已支持国家区号的完整手机号。');
  });

  it('falls back to the generic failure text for unknown codes', () => {
    vi.stubGlobal('navigator', { language: 'zh-CN' });

    expect(authError(new Error('some_unknown_code'))).toBe(authCopy.failed);
  });
});
