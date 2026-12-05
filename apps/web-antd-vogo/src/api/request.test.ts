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
  'core.errors.apiNotFound': '接口不存在或请求方法错误',
  'core.errors.requestFailed': 'Request failed. Please try again later.',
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

  it('shows the message the server translated for the request language', () => {
    const message = resolveResponseErrorMessage(
      'Request failed',
      {
        response: {
          data: {
            code: 30_003,
            message: 'Incorrect username or password.',
            reason: 'auth.credentials_invalid',
          },
          status: 400,
        },
      },
      'en-US',
      translate,
    );

    expect(message).toBe('Incorrect username or password.');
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

  it('shows the translated Agent Manager message with its diagnostic reference', () => {
    const message = resolveResponseErrorMessage(
      'Request failed',
      {
        config: { url: '/admin/agent-manager/configurations/package' },
        response: {
          data: {
            code: 30_005,
            message: 'The Agent package is not ready. Check the server configuration.',
            reason: 'agent.package_not_ready',
            traceId: 'trace-safe',
          },
          status: 400,
        },
      },
      'en-US',
      translate,
    );

    expect(message).toBe(
      'The Agent package is not ready. Check the server configuration. Diagnostic reference: trace-safe',
    );
  });

  it('falls back to the X-Request-Id header and drops unsafe references', () => {
    const fromHeader = resolveResponseErrorMessage(
      'Request failed',
      {
        config: { url: '/admin/agent-manager/environments/save' },
        response: {
          data: { code: 30_005, message: 'The runtime environment does not exist.' },
          headers: { 'x-request-id': 'request-1' },
          status: 400,
        },
      },
      'en-US',
      translate,
    );
    const unsafe = resolveResponseErrorMessage(
      'Request failed',
      {
        config: { url: '/admin/agent-manager/environments/save' },
        response: {
          data: {
            code: 30_005,
            message: 'The runtime environment does not exist.',
            traceId: '<script>',
          },
          status: 400,
        },
      },
      'en-US',
      translate,
    );

    expect(fromHeader).toBe(
      'The runtime environment does not exist. Diagnostic reference: request-1',
    );
    expect(unsafe).toBe('The runtime environment does not exist.');
  });

  it('uses the localized fallback for untranslated Agent Manager messages', () => {
    const message = resolveResponseErrorMessage(
      'Request failed',
      {
        config: { url: '/admin/agent-manager/configurations/package' },
        response: {
          data: { code: 30_005, message: '尚未改成编码的提示', traceId: 'trace-safe' },
          status: 400,
        },
      },
      'en-US',
      translate,
    );

    expect(message).toBe(
      'Request failed. Please try again later. Diagnostic reference: trace-safe',
    );
  });
});
