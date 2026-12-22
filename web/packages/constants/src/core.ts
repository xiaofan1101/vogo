/**
 * @zh_CN 登录页面 url 地址
 */
export const LOGIN_PATH = '/auth/login';

/**
 * @zh_CN 全局搜索历史在 localStorage 里的键；退出登录时清除，避免下一个账号看到上一个账号打开过的菜单。
 */
export function globalSearchHistoryKey(): string {
  return `__search-history-${location.hostname}__`;
}
