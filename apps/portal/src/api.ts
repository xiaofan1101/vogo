const API_BASE = import.meta.env.VITE_API_BASE || "";
const TENANT_ID = import.meta.env.VITE_TENANT_ID || "default";

export interface SiteConfig {
  tenantId: string;
  name: string;
  systemName: string;
  domain: string;
  logo: string;
  theme: Record<string, any>;
}

export interface BlockItem {
  id: number;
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
  id: number;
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
  memberId: number;
  username: string;
  nickname: string;
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  headers.set("Content-Type", "application/json");
  const token = localStorage.getItem("portalToken");
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  const response = await fetch(`${API_BASE}${path}`, { ...options, headers });
  const body = await response.json();
  if (!response.ok || body.code !== 0) {
    throw new Error(body.error || body.message || "请求失败");
  }
  return body.data;
}

export function getHomeDataApi() {
  return request<HomeData>(`/portal/cms/home?tenantId=${encodeURIComponent(TENANT_ID)}`);
}

export function getArticleListApi() {
  return request<{ items: ArticleItem[]; total: number }>(
    `/portal/cms/articles?tenantId=${encodeURIComponent(TENANT_ID)}&page=1&pageSize=8`,
  );
}

export function registerApi(data: {
  email?: string;
  nickname?: string;
  password: string;
  phone?: string;
  username: string;
}) {
  return request<unknown>("/portal/member/register", {
    body: JSON.stringify({ ...data, tenantId: TENANT_ID }),
    method: "POST",
  });
}

export function loginApi(data: { password: string; username: string }) {
  return request<LoginResult>("/portal/member/login", {
    body: JSON.stringify({ ...data, tenantId: TENANT_ID }),
    method: "POST",
  });
}

export function getProfileApi() {
  return request<any>("/portal/member/profile");
}
