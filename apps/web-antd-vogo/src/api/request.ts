/**
 * 该文件可自行根据业务逻辑进行调整
 */
import type { RequestClientOptions } from '@vben/request';

import { useAppConfig } from '@vben/hooks';
import { preferences } from '@vben/preferences';
import {
  authenticateResponseInterceptor,
  defaultResponseInterceptor,
  errorMessageResponseInterceptor,
  RequestClient,
} from '@vben/request';
import { useAccessStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { fieldAwarePayload } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { useAuthStore } from '#/store';
import { rateLimitRetryAfterMs } from '#/utils/retry-after';

import { refreshTokenApi } from './core';

const { apiURL } = useAppConfig(import.meta.env, import.meta.env.PROD);
export const apiBaseURL = apiURL;

const agentManagerErrorCodes = new Set([
  'configuration_not_found',
  'kms_authentication_failed',
  'kms_decryption_failed',
  'kms_provider_unavailable',
  'secret_not_found',
  'template_invalid',
  'template_missing',
]);

function safeDiagnosticReference(value: unknown) {
  if (typeof value !== 'string' || value.length > 128) return '';
  return /^[a-zA-Z0-9._:-]+$/.test(value) ? value : '';
}

export function resolveResponseErrorMessage(
  msg: string,
  error: any,
  locale = preferences.app.locale,
  translate: typeof $t = $t,
) {
  const status = error?.response?.status;
  const responseData =
    error?.response?.data ??
    (error?.code !== undefined || typeof error?.message === 'string' ? error : {});
  const bodyMessage = responseData?.error ?? responseData?.message ?? '';

  if (status === 404 || status === 405) {
    return translate('core.errors.apiNotFound');
  }
  if (status >= 400 && bodyMessage === 'success') {
    return error?.response?.statusText || msg;
  }
  const requestUrl = error?.config?.url ?? error?.response?.config?.url ?? '';
  if (typeof requestUrl === 'string' && requestUrl.includes('/agent-manager/')) {
    const detail =
      responseData?.data && typeof responseData.data === 'object'
        ? responseData.data
        : responseData;
    const errorCode =
      detail?.errorCode ?? detail?.error_code ?? detail?.reason ?? detail?.code ?? 'unknown';
    const translationKey = agentManagerErrorCodes.has(errorCode)
      ? `agent-manager.errors.${errorCode}`
      : 'agent-manager.errors.unknown';
    const translated = translate(translationKey);
    const reference = safeDiagnosticReference(
      detail?.traceId ??
        detail?.trace_id ??
        detail?.requestId ??
        detail?.request_id ??
        responseData?.traceId ??
        responseData?.requestId ??
        error?.response?.headers?.get?.('x-trace-id') ??
        error?.response?.headers?.['x-trace-id'] ??
        error?.response?.headers?.get?.('x-request-id') ??
        error?.response?.headers?.['x-request-id'],
    );
    return reference
      ? translate('agent-manager.common.errorWithReference', {
          message: translated,
          reference,
        })
      : translated;
  }
  const resolved = bodyMessage || msg;
  if (locale === 'en-US' && /[\u3400-\u9fff]/u.test(resolved)) {
    const knownMessages: Record<string, string> = {
      'Token 已过期或无效': 'core.errors.tokenInvalid',
      密码错误: 'core.errors.incorrectPassword',
    };
    return translate(knownMessages[resolved] ?? 'core.errors.requestFailed');
  }
  return resolved;
}

/**
 * 限流提示去重：同一次限流（Retry-After 时间内）只提示一次。并发请求同时被 429 时（例如批量上传按并发上限同时发出的几个文件），
 * 不逐个弹出错误；返回 false 表示这次错误不再提示。
 */
export function createRateLimitNoticeFilter(
  now: () => number = Date.now,
): (error: unknown) => boolean {
  let quietUntil = 0;
  return (error: unknown) => {
    const retryAfter = rateLimitRetryAfterMs(error);
    if (retryAfter === undefined) return true;
    const current = now();
    if (current < quietUntil) return false;
    quietUntil = current + retryAfter;
    return true;
  };
}

function createRequestClient(baseURL: string, options?: RequestClientOptions) {
  const client = new RequestClient({
    ...options,
    baseURL,
  });

  /**
   * 重新认证逻辑
   */
  async function doReAuthenticate() {
    console.warn('Access token or refresh token is invalid or expired. ');
    const accessStore = useAccessStore();
    const authStore = useAuthStore();
    accessStore.setAccessToken(null);
    if (preferences.app.loginExpiredMode === 'modal' && accessStore.isAccessChecked) {
      accessStore.setLoginExpired(true);
    } else {
      await authStore.logout();
    }
  }

  /**
   * 刷新token逻辑
   */
  async function doRefreshToken() {
    const accessStore = useAccessStore();
    const resp = await refreshTokenApi();
    const newToken = resp.data;
    accessStore.setAccessToken(newToken);
    return newToken;
  }

  function formatToken(token: null | string) {
    return token ? `Bearer ${token}` : null;
  }

  // 请求头处理
  client.addRequestInterceptor({
    fulfilled: async (config) => {
      const accessStore = useAccessStore();

      config.headers.Authorization = formatToken(accessStore.accessToken);
      config.headers['Accept-Language'] = preferences.app.locale;
      config.data = fieldAwarePayload(config.method || 'GET', config.url || '', config.data);
      return config;
    },
  });

  // 处理返回的响应数据格式
  client.addResponseInterceptor(
    defaultResponseInterceptor({
      codeField: 'code',
      dataField: 'data',
      successCode: 0,
    }),
  );

  // token过期的处理
  client.addResponseInterceptor(
    authenticateResponseInterceptor({
      client,
      doReAuthenticate,
      doRefreshToken,
      enableRefreshToken: preferences.app.enableRefreshToken,
      formatToken,
    }),
  );

  // 通用的错误处理,如果没有进入上面的错误处理逻辑，就会进入这里
  const shouldNotify = createRateLimitNoticeFilter();
  client.addResponseInterceptor(
    errorMessageResponseInterceptor((msg: string, error) => {
      if (!shouldNotify(error)) return;
      message.error(resolveResponseErrorMessage(msg, error));
    }),
  );

  return client;
}

export const requestClient = createRequestClient(apiURL, {
  responseReturn: 'data',
});

export const baseRequestClient = new RequestClient({ baseURL: apiURL });
