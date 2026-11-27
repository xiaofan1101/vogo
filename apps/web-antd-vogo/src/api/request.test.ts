import { describe, expect, it } from 'vitest';

import { createRateLimitNoticeFilter, resolveResponseErrorMessage } from './request';

describe('createRateLimitNoticeFilter', () => {
  it('shows one rate limit message per Retry-After window', () => {
    let now = 1000;
    const shouldNotify = createRateLimitNoticeFilter(() => now);
    const limited = { response: { headers: { 'retry-after': '3' }, status: 429 } };

    expect(shouldNotify(limited)).toBe(true);
    expect(shouldNotify(limited)).toBe(false);
    expect(shouldNotify({ response: { status: 500 } })).toBe(true);
    now += 3000;
    expect(shouldNotify(limited)).toBe(true);
  });
});

const messages = {
  'agent-manager.common.errorWithReference': '{message} Diagnostic reference: {reference}',
  'agent-manager.errors.kms_decryption_failed': 'Check the saved KMS ciphertext and key.',
  'agent-manager.errors.unknown': 'Check the input or ask an administrator to inspect Server logs.',
  'core.errors.apiNotFound': '接口不存在或请求方法错误',
  'core.errors.incorrectPassword': 'Incorrect password',
  'core.errors.requestFailed': 'Request failed. Please try again later.',
  'core.errors.tokenInvalid': 'The token is invalid or has expired',
};

const translate = (key: string, ...args: unknown[]) => {
  const values = args.find(
    (value): value is Record<string, string> => Boolean(value) && typeof value === 'object',
  );
  let value = messages[key as keyof typeof messages] ?? key;
  for (const [name, replacement] of Object.entries(values ?? {})) {
    value = value.replace(`{${name}}`, replacement);
  }
  return value;
};

describe('resolveResponseErrorMessage', () => {
  it('does not show success for a 404 response body', () => {
    const message = resolveResponseErrorMessage(
      'Request failed with status code 404',
      {
        response: {
          data: {
            code: 0,
            data: null,
            message: 'success',
          },
          status: 404,
          statusText: 'Not Found',
        },
      },
      'zh-CN',
      translate,
    );

    expect(message).toBe('接口不存在或请求方法错误');
  });

  it('keeps business error messages for non-404 responses', () => {
    const message = resolveResponseErrorMessage('Request failed', {
      response: {
        data: {
          code: 30_003,
          message: '密码错误',
        },
        status: 400,
        statusText: 'Bad Request',
      },
    });

    expect(message).toBe('密码错误');
  });

  it('keeps message from plain backend error body', () => {
    const message = resolveResponseErrorMessage('内部服务器错误，请稍后再试。', {
      code: 10_002,
      data: null,
      message: 'Token 已过期或无效',
    });

    expect(message).toBe('Token 已过期或无效');
  });

  it('translates known Chinese backend messages in English mode', () => {
    const message = resolveResponseErrorMessage(
      'Request failed',
      {
        response: {
          data: { code: 30_003, message: '密码错误' },
          status: 400,
        },
      },
      'en-US',
      translate,
    );

    expect(message).toBe('Incorrect password');
  });

  it('uses a localized safe fallback for unknown Chinese backend messages', () => {
    const message = resolveResponseErrorMessage(
      'Request failed',
      {
        response: {
          data: { code: 20_002, message: '这是一条尚未本地化的服务端错误' },
          status: 400,
        },
      },
      'en-US',
      translate,
    );

    expect(message).toBe('Request failed. Please try again later.');
  });

  it('maps stable Agent Manager error codes without exposing raw provider errors', () => {
    const message = resolveResponseErrorMessage(
      'Request failed',
      {
        config: { url: '/admin/agent-manager/configurations/secrets/test' },
        response: {
          data: {
            code: 50_000,
            data: { code: 'kms_decryption_failed', traceId: 'trace-safe' },
            message: 'provider SDK error containing internal details',
          },
          status: 400,
        },
      },
      'en-US',
      translate,
    );

    expect(message).toBe(
      'Check the saved KMS ciphertext and key. Diagnostic reference: trace-safe',
    );
  });

  it('uses an actionable safe fallback for unknown Agent Manager errors', () => {
    const message = resolveResponseErrorMessage(
      'Request failed',
      {
        config: { url: '/admin/agent-manager/configurations/package' },
        response: {
          data: { code: 50_000, message: 'raw template loader internals' },
          status: 500,
        },
      },
      'en-US',
      translate,
    );

    expect(message).toBe('Check the input or ask an administrator to inspect Server logs.');
  });
});
