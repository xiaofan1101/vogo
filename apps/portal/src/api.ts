const API_BASE = import.meta.env.VITE_API_BASE || '/api/v1';
const TENANT_ID = import.meta.env.VITE_TENANT_ID || '';

export interface SiteConfig {
  adminEntryEnabled: boolean;
  tenantId: string;
  name: string;
  systemName: string;
  domain: string;
  logo: string;
  theme: Record<string, any>;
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
  status: number;
  sort: number;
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
  points: number;
  status: number;
  registerAt: string;
  registerIp: string;
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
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

export function getArticleListApi() {
  return request<{ items: ArticleItem[]; total: number }>(
    withTenantQuery('/cms/articles', { page: '1', pageSize: '8' }),
  );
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
