import { describe, expect, it } from 'vitest';

import { resolveResponseErrorMessage } from './request';

const messages = {
  'core.errors.apiNotFound': '接口不存在或请求方法错误',
  'core.errors.incorrectPassword': 'Incorrect password',
  'core.errors.requestFailed': 'Request failed. Please try again later.',
  'core.errors.tokenInvalid': 'The token is invalid or has expired',
};

const translate = (key: string) => messages[key as keyof typeof messages] ?? key;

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
});
