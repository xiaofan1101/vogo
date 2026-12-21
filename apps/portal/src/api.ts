import { copy } from './copy';
import { DEVICE_ID_HEADER, getDeviceId } from './device-id';
import { memberBrowser } from './member/browser-session';
import { setTenantInMaintenance, TENANT_MAINTENANCE_REASON } from './site/maintenance-notice';

const API_BASE = import.meta.env.VITE_API_BASE || '/api/v1';
const TENANT_ID = import.meta.env.VITE_TENANT_ID || '';

export interface SiteConfig {
  adminEntryEnabled: boolean;
  tenantId: string;
  name: string;
  systemName: string;
  domain: string;
  /** 品牌设置：空表示使用内置值。 */
  logo: string;
  favicon: string;
  primaryColor: string;
  /** 页脚信息：版权所有方（未设置时为系统名称）、备案号和客服联系方式。 */
  copyrightOwner: string;
  icp: string;
  servicePhone: string;
  serviceEmail: string;
  template: string;
  /** 租户开放了开发者中心：导航显示入口，第三方开发者可以看接口文档、申请应用。 */
  developerPortal: boolean;
}

export interface BlockItem {
  code: string;
  title: string;
  subtitle: string;
  content: string;
  image: string;
  linkUrl: string;
  extra: Record<string, unknown>;
}

/** 官网首页的 SEO 设置；都为空时首页用站点名称和默认描述。 */
export interface HomeSeo {
  seoTitle: string;
  seoKeywords: string;
  seoDescription: string;
}

/** 首页和文章列表里的文章摘要；正文只由文章详情返回。 */
export interface ArticleItem {
  id: string;
  title: string;
  slug: string;
  summary: string;
  cover: string;
  publishedAt: string;
}

/** 文章详情：正文和文章自己的 SEO 标题、描述（详情页的标题和描述优先使用，留空时用文章标题和摘要）。 */
export interface ArticleDetail extends ArticleItem {
  content: string;
  seoTitle: string;
  seoDescription: string;
}

/** 官网展示的协议：terms 是用户协议，privacy 是隐私政策，developer 是开发者协议。 */
export type LegalKind = 'developer' | 'privacy' | 'terms';

/** 一份协议：正文是占位符已替换的 Markdown，版本是正文的最后修改时间（UTC，RFC3339）。 */
export interface LegalDocument {
  kind: LegalKind;
  title: string;
  content: string;
  version: string;
}

/** 当前生效的协议版本；注册时随同意一起提交，服务端据此拒绝页面打开后已修改的协议。 */
export interface LegalVersions {
  termsVersion: string;
  privacyVersion: string;
}

export interface HomeData {
  site: SiteConfig;
  seo: HomeSeo;
  blocks: BlockItem[];
  articles: ArticleItem[];
  /** 有公开的文档（启用的文档分类下有已发布的文档）：导航据此显示「文档中心」。 */
  hasDocs: boolean;
}

export interface LoginResult {
  tenantId: string;
  memberId: string;
  userId: string;
  username: string;
  nickname: string;
  /** 这次登录恢复了本人注销的账号。 */
  restored: boolean;
  /** 密码正确但会员开启了二次验证：凭 mfaTicket 和动态码调用 /member/mfa/verify 完成登录。 */
  mfaRequired: boolean;
  /** 二次验证票据，5 分钟内有效，最多尝试 5 次。 */
  mfaTicket?: string;
}

export interface MemberProfile {
  mustChangePassword?: boolean;
  mfaSetupRequired?: boolean;
  id: string;
  tenantId: string;
  userId: string;
  username: string;
  phone: string;
  email: string;
  /** 邮箱已在账号安全里用验证码验证；找回密码只发到已验证的邮箱。 */
  emailVerified: boolean;
  /** 平台邮件服务可用；为 false 时更换邮箱入口置灰。 */
  emailChangeAvailable: boolean;
  nickname: string;
  realName: string;
  avatarAttachmentId: string;
  avatarUrl: string;
  gender: number;
  birthday: string;
  levelId: string;
  groupId: string;
  points: number;
  balance: number;
  status: number;
  registerAt: string;
  registerIp: string;
  /** 注销后账号保留的年数，满期后清除个人数据。 */
  deletedRetentionYears: number;
  /** 注销后的冷静期天数：期间重新登录即恢复，满期释放账号名、手机号和第三方账号。 */
  deletedReleaseDays: number;
  /** 租户维护中（平台给这个租户设了维护，或平台整体维护）：只能查看、不能修改，页面顶部显示提示条。 */
  tenantInMaintenance: boolean;
}

export interface CheckinStatus {
  checkedIn: boolean;
  checkinDate: string;
  rewardPoints: number;
  points: number;
}

export interface PointsLogItem {
  id: string;
  changeType: string;
  points: number;
  balance: number;
  reason: string;
  createdAt: string;
}

export interface BalanceLogItem {
  id: string;
  changeType: string;
  amount: number;
  beforeBalance: number;
  afterBalance: number;
  bizNo: string;
  reason: string;
  createdAt: string;
}

export interface MemberNoticeItem {
  id: string;
  title: string;
  content: string;
  isRead: boolean;
  readAt: string;
  publishedAt: string;
}

export interface MemberMenuItem {
  id: string;
  pid: string;
  name: string;
  path: string;
  icon: string;
  menuType: 'link' | 'menu';
  external: boolean;
  sort: number;
}

/** 文档目录里的一个分类：目录按层取（getDocumentTreeApi），分类下的文档点开时按页取（getCategoryDocumentsApi）。 */
export interface DocumentCategoryItem {
  id: string;
  /** 上级分类，顶层为 '0'。 */
  pid: string;
  name: string;
  slug: string;
  sort: number;
  /** 直接挂在这个分类下（不含子分类）已发布的文档数。 */
  documentCount: number;
  /** 下面有启用的子分类，点开时再按 pid 取下一层。 */
  hasChildren: boolean;
}

/** 目录的一层（一页）：总数最多数到 10000 个，也只能翻到前 10000 个。 */
export interface DocumentCategoryPage {
  items: DocumentCategoryItem[];
  total: number;
  totalCapped?: boolean;
}

/**
 * 文档详情：categoryPath 是从顶层到文档所在分类的分类链。所在分类自己或上级停用的文档打不开（按文档不存在返回），
 * 只有分类层数超过服务端上限（32 层）时链为空。
 */
export interface DocumentDetail {
  item: DocumentItem;
  categoryPath: DocumentCategoryItem[];
}

/** 文档列表里的一篇文档：只有标题和摘要，正文和 SEO 设置由文档详情返回。 */
export interface DocumentSummaryItem {
  id: string;
  categoryId: string;
  title: string;
  slug: string;
  summary: string;
}

/** 一页文档：总数最多数到 10000 条（totalCapped 表示实际更多），也只能翻到前 10000 条。 */
export interface DocumentPage {
  items: DocumentSummaryItem[];
  total: number;
  totalCapped?: boolean;
}

export interface DocumentItem {
  id: string;
  categoryId: string;
  categoryName: string;
  title: string;
  slug: string;
  summary: string;
  content: string;
  sort: number;
  seoTitle: string;
  seoKeywords: string;
  seoDescription: string;
  publishedAt: string;
}

/** 接口返回的业务错误；code 是服务端的错误码（如 30006 需要图形验证码），网关故障等没有错误码时为 undefined。 */
/** 失败较多后要求图形验证码但没有提交（captcha_required）。 */
export const CAPTCHA_REQUIRED_CODE = 30_006;

/** 图形验证码：captchaId 随登录提交，image 是可直接放进 img src 的 data URL。 */
export interface Captcha {
  captchaId: string;
  image: string;
}

let unauthorizedHandler: (() => void) | undefined;

/** 登记会员会话失效（已登录请求返回 401）时的处理：结束本地会员会话。 */
export function onMemberUnauthorized(handler: () => void): void {
  unauthorizedHandler = handler;
}

export async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  headers.set('Content-Type', 'application/json');
  // 所有请求都带设备标识，服务端据此识别新设备登录；取不到时不带。
  const deviceId = getDeviceId();
  if (deviceId) {
    headers.set(DEVICE_ID_HEADER, deviceId);
  }
  const url = `${API_BASE}${path}`;
  if (new URL(url, location.href).origin !== location.origin) {
    throw new ApiError(copy.requestFailed, 0);
  }
  const memberRequest = isMemberSessionPath(path);
  if (memberRequest && !memberBrowser.transportAllowed) {
    throw new ApiError(copy.cookieRequired, 0);
  }
  const current = memberRequest ? memberBrowser.capture() : undefined;
  const method = options.method?.toUpperCase() ?? 'GET';
  if (current) {
    if (['GET', 'HEAD'].includes(method)) {
      if (!current()) throw new DOMException('', 'AbortError');
    } else {
      headers.set('X-CSRF-Token', memberBrowser.csrf());
    }
  }
  const response = await fetch(url, { ...options, credentials: 'same-origin', headers });
  const body = await readResponseBody(response);
  // 读 JSON 期间也可能换账号。确认归属后才处理 401、维护状态及登录结果。
  if (current) {
    let transition: 'login' | 'logout' | undefined;
    if (method === 'POST' && response.ok && body?.code === 0) {
      const data = body.data as undefined | { mfaRequired?: boolean; status?: string };
      if (path === '/member/logout' || path === '/member/account/delete') {
        transition = 'logout';
      } else if (
        (path === '/member/login' && data?.mfaRequired === false) ||
        data?.status === 'authenticated'
      ) {
        transition = 'login';
      }
    }
    if (!current(transition)) throw new DOMException('', 'AbortError');
    if (response.status === 401 && memberBrowser.hint) unauthorizedHandler?.();
    if (transition === 'login' && !memberBrowser.acceptLogin()) {
      throw new ApiError(copy.cookieRequired, 0);
    }
  }
  if (body?.reason === TENANT_MAINTENANCE_REASON) {
    setTenantInMaintenance(true);
  }
  if (!response.ok || body?.code !== 0) {
    throw new ApiError(
      body?.error || body?.message || copy.requestFailed,
      response.status,
      body?.code,
      body?.reason || undefined,
    );
  }
  return body.data as T;
}

/** 接口返回的错误，带 HTTP 状态码，页面据此区分“内容不存在”和网络、服务故障。 */
/** 接口错误：status 是 HTTP 状态码，code 是响应体里的业务错误码（如 30006 要求图形验证码）。 */
export class ApiError extends Error {
  readonly code?: number;
  /** 提示的编码（如 member_auth.mfa_ticket_invalid）：需要按错误分支处理时认它；message 已由服务端按浏览器语言翻译。 */
  readonly reason?: string;
  readonly status: number;

  constructor(message: string, status: number, code?: number, reason?: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.reason = reason;
  }
}

/**
 * 详情接口找不到内容时返回 400（如“文章不存在”“文档不存在”，别名不合法也是 400）或 404；
 * 网络错误、限流（429）和服务故障（5xx）不算不存在，仍按请求失败处理。
 */
export function isNotFoundError(error: unknown): boolean {
  return error instanceof ApiError && (error.status === 400 || error.status === 404);
}

interface ResponseBody {
  code?: number;
  data?: unknown;
  error?: string;
  message?: string;
  reason?: string;
}

/** 网关故障时返回的是 HTML 错误页而不是 JSON，这时按请求失败处理，不把解析错误显示给用户。 */
async function readResponseBody(response: Response): Promise<ResponseBody | undefined> {
  try {
    return (await response.json()) as ResponseBody;
  } catch {
    return undefined;
  }
}

/** 带会员会话（Cookie 和 CSRF）的接口：会员中心，以及开发者中心里除公开文档外的接口。 */
function isMemberSessionPath(path: string): boolean {
  if (path.startsWith('/member/')) return true;
  return path.startsWith('/developer/') && !path.startsWith('/developer/docs');
}

function withTenantQuery(path: string, params: Record<string, string> = {}) {
  const query = new URLSearchParams(params);
  if (TENANT_ID) {
    query.set('tenantId', TENANT_ID);
  }
  const search = query.toString();
  return search ? `${path}?${search}` : path;
}

function withTenantBody<T extends object>(data: T) {
  return TENANT_ID ? { ...data, tenantId: TENANT_ID } : data;
}

export function getHomeDataApi() {
  return request<HomeData>(withTenantQuery('/cms/home'));
}

export function getArticleListApi(page = 1, pageSize = 8) {
  return request<{ items: ArticleItem[]; total: number }>(
    withTenantQuery('/cms/articles', { page: String(page), pageSize: String(pageSize) }),
  );
}

export function getArticleDetailApi(slug: string) {
  return request<{ item: ArticleDetail }>(withTenantQuery('/cms/article/detail', { slug }));
}

export function getLegalDocumentApi(kind: LegalKind) {
  return request<LegalDocument>(withTenantQuery('/site/legal', { kind }));
}

export function getLegalVersionsApi() {
  return request<LegalVersions>(withTenantQuery('/site/legal/versions'));
}

export function registerApi(
  data: LegalVersions & {
    agreed: boolean;
    birthday?: string;
    nickname?: string;
    password: string;
    realName?: string;
    username: string;
  },
) {
  return request<unknown>('/member/register', {
    body: JSON.stringify(withTenantBody(data)),
    method: 'POST',
  });
}

export function loginApi(data: {
  /** 图形验证码答案；服务端要求验证码后才提交 */
  captchaAnswer?: string;
  captchaId?: string;
  password: string;
  username: string;
}) {
  return request<LoginResult>('/member/login', {
    body: JSON.stringify(withTenantBody(data)),
    method: 'POST',
  });
}

/** 会员找回密码方式：sms 按登录手机号发送，email 按会员账号发送到会员绑定的邮箱。 */
export type PasswordForgotChannel = 'email' | 'sms';

/** 找回密码可用方式，只反映短信、邮件通道是否已配置，与会员账号无关。 */
export interface PasswordForgotOptions {
  email: boolean;
  sms: boolean;
}

/** 找回的账号：短信方式填 phone，邮件方式填 username；两步都提交同一个值。 */
export interface PasswordForgotTarget {
  channel: PasswordForgotChannel;
  phone?: string;
  username?: string;
}

/** 发送结果对任何输入都相同，不透露账号是否存在、是否绑定该方式。 */
export interface PasswordForgotSendResult {
  message: string;
  retryAfterSeconds: number;
}

export function getPasswordForgotOptionsApi() {
  return request<PasswordForgotOptions>(withTenantQuery('/member/password/forgot/options'));
}

/** 发送找回密码验证码：每次都要带一张图形验证码（GET /captcha）。 */
export function sendPasswordForgotCodeApi(
  data: PasswordForgotTarget & { captchaAnswer: string; captchaId: string },
) {
  return request<PasswordForgotSendResult>('/member/password/forgot/send', {
    body: JSON.stringify(withTenantBody(data)),
    method: 'POST',
  });
}

export function resetForgottenPasswordApi(
  data: PasswordForgotTarget & { code: string; invitation?: boolean; newPassword: string },
) {
  return request<unknown>('/member/password/forgot/reset', {
    body: JSON.stringify(withTenantBody(data)),
    method: 'POST',
  });
}

/** 获取一张图形验证码：2 分钟内有效，提交一次即作废。 */
export function getCaptchaApi() {
  return request<Captcha>('/captcha');
}

export function getProfileApi() {
  return request<MemberProfile>('/member/profile');
}

/** 保存会员资料；邮箱不在其中，要在账号安全里用验证码更换。 */
export function updateProfileApi(data: {
  avatarAttachmentId?: string;
  birthday?: string;
  gender?: number;
  nickname?: string;
  realName?: string;
}) {
  return request<unknown>('/member/profile/update', {
    body: JSON.stringify(data),
    method: 'POST',
  });
}

export function changePasswordApi(data: { newPassword: string; oldPassword: string }) {
  return request<unknown>('/member/password/change', {
    body: JSON.stringify(data),
    method: 'POST',
  });
}

export function getCheckinStatusApi() {
  return request<CheckinStatus>('/member/checkin/status');
}

export function checkinApi() {
  return request<CheckinStatus>('/member/checkin', { method: 'POST' });
}

export function getPointsLogsApi(page = 1, pageSize = 20) {
  return request<{ items: PointsLogItem[]; total: number }>(
    `/member/points/logs?page=${page}&pageSize=${pageSize}`,
  );
}

export function getBalanceLogsApi(page = 1, pageSize = 20) {
  return request<{ balance: number; items: BalanceLogItem[]; total: number }>(
    `/member/balance/logs?page=${page}&pageSize=${pageSize}`,
  );
}

export function getMemberNoticesApi(page = 1, pageSize = 20) {
  return request<{ items: MemberNoticeItem[]; total: number }>(
    `/member/notices?page=${page}&pageSize=${pageSize}`,
  );
}

export function markMemberNoticesReadApi(ids: string[]) {
  return request<unknown>('/member/notices/read', {
    body: JSON.stringify({ ids }),
    method: 'POST',
  });
}

export function getMemberMenusApi() {
  return request<{ items: MemberMenuItem[] }>('/member/menus');
}

/** 按页取文档目录的一层：pid 为上级分类，'0' 是顶层；每页最多 50 个。 */
export function getDocumentTreeApi(pid = '0', page = 1, pageSize = 50) {
  return request<DocumentCategoryPage>(
    withTenantQuery('/docs/tree', { page: String(page), pageSize: String(pageSize), pid }),
  );
}

/** 按页取一个分类下已发布的文档，顺序是排序号、发布时间倒序。 */
export function getCategoryDocumentsApi(categoryId: string, page = 1, pageSize = 20) {
  return request<DocumentPage>(
    withTenantQuery('/docs/documents', {
      categoryId,
      page: String(page),
      pageSize: String(pageSize),
    }),
  );
}

export function searchDocumentsApi(keyword: string, page = 1, pageSize = 20) {
  return request<{ items: DocumentItem[]; total: number }>(
    withTenantQuery('/docs/search', { page: String(page), pageSize: String(pageSize), q: keyword }),
  );
}

export function getDocumentDetailApi(slug: string) {
  return request<DocumentDetail>(withTenantQuery('/docs/detail', { slug }));
}

/** 开发者资料：exists 为 false 时还不是开发者；协议版本不一致时要重新同意才能签发 Token。 */
export interface DeveloperProfile {
  exists: boolean;
  displayName: string;
  contactName: string;
  website: string;
  status: number;
  agreementVersion: string;
  currentAgreementVersion: string;
  email: string;
  emailVerified: boolean;
  /** 开发者签发 Token 的最长有效天数。 */
  maxTokenDays: number;
}

export type DeveloperAppStatus = 'active' | 'disabled' | 'pending' | 'rejected';

export interface DeveloperApp {
  id: string;
  name: string;
  description: string;
  status: DeveloperAppStatus;
  apiCodes: string[];
  configAppName: string;
  configEnvironmentName: string;
  namespaceScopes: string[];
  jobName: string;
  ipAllowlist: string[];
  ipAllowlistRequired: boolean;
  rateLimitPerMinute: number;
  dailyQuota: number;
  pendingApiCodes: string[];
  pendingReason: string;
  pendingAt: string;
  reviewRemark: string;
  reviewedAt: string;
  activeTokens: number;
  lastUsedAt: string;
  createdAt: string;
}

export type DeveloperTokenState = 'active' | 'disabled' | 'expired' | 'expiring';
export type DeveloperTokenGrace = '1h' | '7d' | '24h' | '30d' | 'none';

export interface DeveloperToken {
  id: string;
  appId: string;
  name: string;
  tokenKey: string;
  state: DeveloperTokenState;
  expiresAt: string;
  lastUsedAt: string;
  createdAt: string;
  remark: string;
}

export interface DeveloperDoc {
  code: string;
  name: string;
  serviceName: string;
  method: string;
  path: string;
}

export type DeveloperCallResult = 'denied' | 'error' | 'limited' | 'ok';

export interface DeveloperCallLog {
  id: string;
  appId: string;
  appName: string;
  tokenKey: string;
  apiCode: string;
  method: string;
  path: string;
  clientIp: string;
  httpStatus: number;
  result: DeveloperCallResult;
  reason: string;
  durationMs: number;
  traceId: string;
  createdAt: string;
}

export interface DeveloperUsage {
  statDate: string;
  appId: string;
  apiCode: string;
  total: number;
  ok: number;
  denied: number;
  limited: number;
  error: number;
  avgDurationMs: number;
}

function postJSON<T>(path: string, data: object) {
  return request<T>(path, { body: JSON.stringify(data), method: 'POST' });
}

export function getDeveloperDocsApi() {
  return request<{ items: DeveloperDoc[] }>(withTenantQuery('/developer/docs'));
}
export function getDeveloperDocApi(code: string) {
  return request<{ markdown: string }>(withTenantQuery('/developer/docs/detail', { code }));
}
export function getDeveloperProfileApi() {
  return request<DeveloperProfile>('/developer/profile');
}
export function saveDeveloperProfileApi(data: {
  agreed: boolean;
  agreementVersion: string;
  contactName: string;
  displayName: string;
  website: string;
}) {
  return postJSON<unknown>('/developer/profile/save', data);
}
export function getDeveloperAppsApi() {
  return request<{ items: DeveloperApp[] }>('/developer/apps');
}
export function getDeveloperAppApi(id: string) {
  return request<DeveloperApp>(`/developer/apps/detail?${new URLSearchParams({ id })}`);
}
export function createDeveloperAppApi(data: {
  apiCodes: string[];
  description: string;
  name: string;
  reason: string;
}) {
  return postJSON<{ id: string }>('/developer/apps/create', data);
}
export function updateDeveloperAppApi(data: {
  description: string;
  id: string;
  ipAllowlist: string[];
  name: string;
}) {
  return postJSON<unknown>('/developer/apps/update', data);
}
export function requestDeveloperAppAPIsApi(data: {
  apiCodes: string[];
  id: string;
  reason: string;
}) {
  return postJSON<unknown>('/developer/apps/request', data);
}
export function deleteDeveloperAppApi(id: string) {
  return postJSON<unknown>('/developer/apps/delete', { id });
}
export function getDeveloperTokensApi(appId: string) {
  return request<{ items: DeveloperToken[] }>(
    `/developer/apps/tokens?${new URLSearchParams({ appId })}`,
  );
}
export function createDeveloperTokenApi(data: {
  appId: string;
  expiresAt: string;
  name: string;
  remark: string;
}) {
  return postJSON<{ id: string; token: string }>('/developer/apps/tokens/create', data);
}
export function rotateDeveloperTokenApi(data: {
  expiresAt: string;
  grace: DeveloperTokenGrace;
  id: string;
}) {
  return postJSON<{ token: string }>('/developer/apps/tokens/rotate', data);
}
export function deleteDeveloperTokenApi(id: string) {
  return postJSON<unknown>('/developer/apps/tokens/delete', { id });
}
export function getDeveloperLogsApi(params: { appId: string; page: number; pageSize: number }) {
  const query = new URLSearchParams({
    appId: params.appId,
    page: String(params.page),
    pageSize: String(params.pageSize),
  });
  return request<{ items: DeveloperCallLog[]; total: number; totalCapped: boolean }>(
    `/developer/apps/logs?${query}`,
  );
}
/** from、to 是 UTC 日期（YYYY-MM-DD）。 */
export function getDeveloperUsageApi(params: { appId: string; from: string; to: string }) {
  return request<{ items: DeveloperUsage[] }>(
    `/developer/apps/usage?${new URLSearchParams(params)}`,
  );
}
