import { describe, expect, it } from 'vitest';

import {
  createRateLimitNoticeFilter,
  isQuietReferenceLookup,
  resolveResponseErrorMessage,
} from './request';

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

describe('isQuietReferenceLookup', () => {
  const forbidden = (params: Record<string, unknown>, code = 10_003) => ({
    config: { params, url: '/admin/reference/options' },
    response: { data: { code }, status: 200 },
  });

  it('keeps ID lookups quiet without the parent page permission', () => {
    expect(isQuietReferenceLookup(forbidden({ ids: ['1'], table: 'admin_user' }))).toBe(true);
    expect(
      isQuietReferenceLookup(forbidden({ ids: ['1'], includePath: true, table: 'admin_dept' })),
    ).toBe(true);
  });

  it('still reports searches, other errors and other endpoints', () => {
    expect(isQuietReferenceLookup(forbidden({ keyword: 'a', table: 'admin_user' }))).toBe(false);
    expect(isQuietReferenceLookup(forbidden({ pid: '0', table: 'admin_dept' }))).toBe(false);
    expect(isQuietReferenceLookup(forbidden({ ids: [], table: 'admin_user' }))).toBe(false);
    expect(isQuietReferenceLookup(forbidden({ ids: ['1'], table: 'admin_user' }, 10_001))).toBe(
      false,
    );
    expect(
      isQuietReferenceLookup({
        config: { params: { ids: ['1'] }, url: '/admin/user/list' },
        response: { data: { code: 10_003 } },
      }),
    ).toBe(false);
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
      translate,
    );

    expect(message).toBe('接口不存在或请求方法错误');
  });

  // 断网和超时没有响应，错误对象里是请求库的英文原文，要显示翻译好的提示。
  it('shows the translated message when no response was received', () => {
    const message = resolveResponseErrorMessage('请求超时，请稍后再试。', {
      code: 'ECONNABORTED',
      message: 'timeout of 10000ms exceeded',
      request: {},
    });

    expect(message).toBe('请求超时，请稍后再试。');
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
      translate,
    );

    expect(message).toBe('Incorrect username or password.');
  });

  it('shows data messages as returned, such as an administrator-written maintenance notice', () => {
    const message = resolveResponseErrorMessage(
      'Request failed',
      {
        response: {
          data: { code: 10_003, message: '今晚 22:00 起停机维护一小时' },
          status: 403,
        },
      },
      translate,
    );

    expect(message).toBe('今晚 22:00 起停机维护一小时');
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
        config: { url: '/admin/agent-manager/environments/update' },
        response: {
          data: { code: 30_005, message: 'The runtime environment does not exist.' },
          headers: { 'x-request-id': 'request-1' },
          status: 400,
        },
      },
      translate,
    );
    const unsafe = resolveResponseErrorMessage(
      'Request failed',
      {
        config: { url: '/admin/agent-manager/environments/update' },
        response: {
          data: {
            code: 30_005,
            message: 'The runtime environment does not exist.',
            traceId: '<script>',
          },
          status: 400,
        },
      },
      translate,
    );

    expect(fromHeader).toBe(
      'The runtime environment does not exist. Diagnostic reference: request-1',
    );
    expect(unsafe).toBe('The runtime environment does not exist.');
  });
});
