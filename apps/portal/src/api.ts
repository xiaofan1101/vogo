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
  status: number;
  sort: number;
}

export interface PageItem {
  id: string;
  title: string;
  slug: string;
  status: number;
  sort: number;
  seoTitle: string;
  seoKeywords: string;
  seoDescription: string;
}

export interface ArticleItem {
  id: string;
  title: string;
  slug: string;
  summary: string;
  content: string;
  cover: string;
  type: string;
  publishedAt: string;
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

export async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  headers.set('Content-Type', 'application/json');
  const token = localStorage.getItem('portalToken');
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }
  const response = await fetch(`${API_BASE}${path}`, { ...options, headers });
  const body = await response.json();
  if (!response.ok || body.code !== 0) {
    throw new Error(body.error || body.message || '请求失败');
  }
  return body.data;
}

function withTenantQuery(path: string, params: Record<string, string> = {}) {
  const query = new URLSearchParams(params);
  if (TENANT_ID) {
    query.set('tenantId', TENANT_ID);
  }
  const search = query.toString();
  return search ? `${path}?${search}` : path;
}

function withTenantBody<T extends Record<string, unknown>>(data: T) {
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
  return request<{ item: ArticleItem }>(withTenantQuery('/cms/article/detail', { slug }));
}

export function registerApi(data: {
  birthday?: string;
  email?: string;
  nickname?: string;
  password: string;
  phone?: string;
  realName?: string;
  username: string;
}) {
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
  phone?: string;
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
