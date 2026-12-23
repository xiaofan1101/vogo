/**
 * 该文件可自行根据业务逻辑进行调整
 */
import type { RequestClientOptions } from '@vben/request';

import { useAppConfig } from '@vben/hooks';
import { preferences } from '@vben/preferences';
import {
  CanceledError,
  defaultResponseInterceptor,
  errorMessageResponseInterceptor,
  RequestClient,
} from '@vben/request';
import { useAccessStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { fieldAwarePayload } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { useAuthStore } from '#/store';
import { adminBrowser } from '#/utils/browser-session';
import { getDeviceId } from '#/utils/device-id';
import {
  MFA_SETUP_REQUIRED_CODE,
  responseErrorCode,
  responseErrorReason,
  STEP_UP_MFA_REQUIRED_CODE,
  STEP_UP_REQUIRED_CODE,
  TENANT_MAINTENANCE_REASON,
} from '#/utils/response-error-code';
import { rateLimitRetryAfterMs } from '#/utils/retry-after';
import { showStepUpNotice } from '#/utils/step-up-notice';
import { setTenantMaintenance, tenantMaintenance } from '#/utils/tenant-maintenance';

// 只传用到的变量：把整个 import.meta.env 传进去会让构建把全部 VITE_ 变量内联进产物。
const { apiURL } = useAppConfig(
  { VITE_GLOB_API_URL: import.meta.env.VITE_GLOB_API_URL },
  import.meta.env.PROD,
);
export const apiBaseURL = apiURL;

function safeDiagnosticReference(value: unknown) {
  if (typeof value !== 'string' || value.length > 128) return '';
  return /^[a-zA-Z0-9._:-]+$/.test(value) ? value : '';
}

/** 响应体里报错用到的字段。 */
interface ResponseErrorBody {
  error?: unknown;
  message?: unknown;
  traceId?: unknown;
}

/** 请求失败时拿到的错误：axios 的错误对象，或请求层已经解开的响应体。这里只读下列字段。 */
interface ResponseErrorLike extends ResponseErrorBody {
  code?: unknown;
  config?: { url?: unknown };
  request?: unknown;
  response?: {
    config?: { url?: unknown };
    data?: ResponseErrorBody;
    headers?: Record<string, unknown> & { get?: (name: string) => unknown };
    status?: number;
    statusText?: string;
  };
}

function asResponseError(error: unknown): ResponseErrorLike {
  return typeof error === 'object' && error !== null ? error : {};
}

/** 代理管理报错附带的诊断参考号：响应里的追踪编号（traceId），没有时取响应头 X-Request-Id（服务端写入的同一个值）。 */
function agentManagerDiagnosticReference(
  error: ResponseErrorLike,
  responseData: ResponseErrorBody,
) {
  const headers = error.response?.headers;
  return safeDiagnosticReference(
    responseData.traceId ?? headers?.get?.('x-request-id') ?? headers?.['x-request-id'],
  );
}

export function resolveResponseErrorMessage(
  msg: string,
  rawError: unknown,
  translate: typeof $t = $t,
): string {
  const error = asResponseError(rawError);
  // 没有收到响应（断网、超时）时，错误对象里只有请求库的英文原文，显示请求层翻译好的提示。
  if (!error.response && error.request !== undefined) return msg;
  const status = error.response?.status ?? 0;
  const responseData: ResponseErrorBody =
    error.response?.data ??
    (error.code !== undefined || typeof error.message === 'string' ? error : {});
  const rawMessage = responseData.error ?? responseData.message ?? '';
  // 不是文字的提示（结构异常的响应体）不显示，改用请求层的通用提示。
  const bodyMessage = typeof rawMessage === 'string' ? rawMessage : '';

  if (status === 404 || status === 405) {
    return translate('core.errors.apiNotFound');
  }
  if (status >= 400 && bodyMessage === 'success') {
    return error.response?.statusText || msg;
  }
  // 服务端已按请求语言（Accept-Language）翻译好提示，直接显示；提示是数据（如第三方原文）时原样显示。
  const message = bodyMessage || msg;
  // 代理管理的报错附带诊断参考号，便于管理员按追踪编号查服务端日志。
  const requestUrl = error.config?.url ?? error.response?.config?.url ?? '';
  if (typeof requestUrl === 'string' && requestUrl.includes('/agent-manager/')) {
    const reference = agentManagerDiagnosticReference(error, responseData);
    return reference
      ? translate('agent-manager.common.errorWithReference', { message, reference })
      : message;
  }
  return message;
}

/** 后端 consts.CodeNoPermission。 */
const NO_PERMISSION_CODE = 10_003;

/**
 * 按 ID 回显引用名称（列表名称、编辑框回显）缺少父表页面权限时不提示，页面显示原始 ID。
 * 搜索和逐层浏览是用户主动操作，仍提示无权限。
 */
export function isQuietReferenceLookup(error: unknown): boolean {
  const config = (error as undefined | { config?: { params?: { ids?: unknown }; url?: unknown } })
    ?.config;
  return (
    responseErrorCode(error) === NO_PERMISSION_CODE &&
    config?.url === '/admin/reference/options' &&
    Array.isArray(config.params?.ids) &&
    config.params.ids.length > 0
  );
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

// 这些写请求成功后由服务端轮换本站 Cookie。二次验证第一步仍属于原会话。
const loginPaths = new Set([
  '/admin/auth/identity/callback',
  '/admin/auth/identity/password',
  '/admin/auth/login',
  '/admin/auth/mfa/verify',
]);

function createRequestClient(baseURL: string, options?: RequestClientOptions) {
  const client = new RequestClient({
    ...options,
    baseURL,
  });

  // 只对同源 API 携带写请求证明，浏览器自动携带 HttpOnly Cookie。
  const requests = new WeakMap<object, ReturnType<typeof adminBrowser.capture>>();
  client.addRequestInterceptor({
    fulfilled: async (config) => {
      const url = config.url || '';
      if (
        new URL(config.baseURL || '/', location.href).origin !== location.origin ||
        new URL(url, location.href).origin !== location.origin
      ) {
        throw new Error($t('core.errors.apiNotFound'));
      }
      if (!adminBrowser.transportAllowed) {
        throw new Error($t('core.login.cookieRequired'));
      }
      const current = adminBrowser.capture();
      requests.set(config, current);
      if (['GET', 'HEAD'].includes(config.method?.toUpperCase() ?? 'GET')) {
        if (!current()) throw new CanceledError();
      } else {
        config.headers['X-CSRF-Token'] = adminBrowser.csrf();
      }
      // 调用方指定了语言（如切换语言时按目标语言取菜单）就用指定的。
      config.headers['Accept-Language'] ||= preferences.app.locale;
      // 设备标识只用于识别新设备登录（异常登录提醒）。
      const deviceId = getDeviceId();
      if (deviceId) config.headers['X-Device-Id'] = deviceId;
      config.data = fieldAwarePayload(config.method || 'GET', config.url || '', config.data);
      return config;
    },
  });

  // 在解开业务数据（含下载文件）之前检查响应归属。旧页面收不到新账号的数据，迟到的结果也不能进入新界面。
  client.addResponseInterceptor({
    fulfilled: (response) => {
      const { config, data } = response;
      let transition: 'login' | 'logout' | undefined;
      if (config.method?.toUpperCase() === 'POST' && data?.code === 0) {
        if (config.url === '/admin/auth/logout') transition = 'logout';
        else if (loginPaths.has(config.url ?? '') && !data.data?.mfaRequired) transition = 'login';
      }
      if (!requests.get(config)?.(transition)) throw new CanceledError();
      return response;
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

  // 过期时不再次请求退出，避免 401 重入。旧会话的延迟响应不能清除新账号。
  client.addResponseInterceptor({
    rejected: async (error) => {
      const { config, response } = error;
      const current = requests.get(config ?? response?.config);
      if (current && !current()) throw new CanceledError();
      if (
        response?.status === 401 &&
        config?.url !== '/admin/auth/logout' &&
        adminBrowser.hint &&
        current
      ) {
        adminBrowser.end();
        const accessStore = useAccessStore();
        accessStore.browserSession = null;
        if (preferences.app.loginExpiredMode === 'modal' && accessStore.isAccessChecked) {
          accessStore.setLoginExpired(true);
        } else {
          await useAuthStore().expireSession();
        }
      }
      throw error;
    },
  });

  // 通用的错误处理,如果没有进入上面的错误处理逻辑，就会进入这里
  const shouldNotify = createRateLimitNoticeFilter();
  client.addResponseInterceptor(
    errorMessageResponseInterceptor((msg: string, error) => {
      // 动态码复核框负责提示，避免同时弹出报错。
      if (responseErrorCode(error) === STEP_UP_REQUIRED_CODE) return;
      if (isQuietReferenceLookup(error)) return;
      if (responseErrorCode(error) === STEP_UP_MFA_REQUIRED_CODE) {
        showStepUpNotice(responseErrorReason(error), resolveResponseErrorMessage(msg, error));
        return;
      }
      // 会话中途被要求绑定二次验证：不在当前页面逐个报错，直接转到绑定页。
      if (responseErrorCode(error) === MFA_SETUP_REQUIRED_CODE) {
        void useAuthStore().requireMfaSetup();
        return;
      }
      // 租户维护中：顶部中间的「维护中」立即出现（打开页面之后才进入维护的情况），报错照常提示。
      if (responseErrorReason(error) === TENANT_MAINTENANCE_REASON && !tenantMaintenance.value) {
        setTenantMaintenance('unknown');
      }
      if (!shouldNotify(error)) return;
      message.error(resolveResponseErrorMessage(msg, error));
    }),
  );

  return client;
}

/** 列表接口函数的第二个参数：大表列表数真实总数的请求要能取消，超时也要放宽（见 useListTotal）。 */
export interface ListRequestOptions {
  signal?: AbortSignal;
  timeout?: number;
}

export const requestClient = createRequestClient(apiURL, {
  responseReturn: 'data',
});
