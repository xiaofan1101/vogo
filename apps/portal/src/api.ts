import { copy } from './copy';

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
  id: string;
  pageSlug: string;
  code: string;
  title: string;
  subtitle: string;
  content: string;
  image: string;
  linkUrl: string;
  extra: Record<string, unknown>;
}

export interface PageItem {
  id: string;
  title: string;
  slug: string;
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

export interface ArticleDetail extends ArticleItem {
  content: string;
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
  page: PageItem;
  blocks: BlockItem[];
  articles: ArticleItem[];
}

export interface LoginResult {
  accessToken: string;
  tenantId: string;
  memberId: string;
  userId: string;
  username: string;
  nickname: string;
}

export interface MemberProfile {
  id: string;
  tenantId: string;
  userId: string;
  username: string;
  phone: string;
  email: string;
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

let unauthorizedHandler: (() => void) | undefined;

/** 登记会员令牌失效（带令牌的请求返回 401）时的处理：结束本地会员会话。 */
export function onMemberUnauthorized(handler: () => void): void {
  unauthorizedHandler = handler;
}

export async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  headers.set('Content-Type', 'application/json');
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
    throw new Error(body?.error || body?.message || copy.requestFailed);
  }
  return body.data as T;
}

interface ResponseBody {
  code?: number;
  data?: unknown;
  error?: string;
  message?: string;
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
    email?: string;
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

export function loginApi(data: { password: string; username: string }) {
  return request<LoginResult>('/member/login', {
    body: JSON.stringify(withTenantBody(data)),
    method: 'POST',
  });
}

export function getProfileApi() {
  return request<MemberProfile>('/member/profile');
}

export function updateProfileApi(data: {
  avatarAttachmentId?: string;
  birthday?: string;
  email?: string;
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
