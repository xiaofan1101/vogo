import { copy } from './copy';
import { DEVICE_ID_HEADER, getDeviceId } from './device-id';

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

/** 官网展示的协议：terms 是用户协议，privacy 是隐私政策。 */
export type LegalKind = 'privacy' | 'terms';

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
}

export interface LoginResult {
  /** mfaRequired 为 true 时为空：还要完成二次验证才签发令牌。 */
  accessToken: string;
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
  /** 注销后账号保留的年数。 */
  deletedRetentionYears: number;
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

export interface DocumentCategoryItem {
  id: string;
  pid: string;
  name: string;
  slug: string;
  sort: number;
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

/** 登记会员令牌失效（带令牌的请求返回 401）时的处理：结束本地会员会话。 */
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
  const token = localStorage.getItem('portalToken');
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }
  const response = await fetch(`${API_BASE}${path}`, { ...options, headers });
  if (response.status === 401 && token) {
    unauthorizedHandler?.();
  }
  const body = await readResponseBody(response);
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
  data: PasswordForgotTarget & { code: string; newPassword: string },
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

export function getDocumentTreeApi() {
  return request<{ categories: DocumentCategoryItem[]; documents: DocumentItem[] }>(
    withTenantQuery('/docs/tree'),
  );
}

export function searchDocumentsApi(keyword: string, page = 1, pageSize = 20) {
  return request<{ items: DocumentItem[]; total: number }>(
    withTenantQuery('/docs/search', { page: String(page), pageSize: String(pageSize), q: keyword }),
  );
}

export function getDocumentDetailApi(slug: string) {
  return request<{ item: DocumentItem }>(withTenantQuery('/docs/detail', { slug }));
}
