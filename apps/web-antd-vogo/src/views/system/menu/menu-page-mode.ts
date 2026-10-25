import type { MenuApi } from '#/api/system/menu';

import { MENU_TYPE } from './menu-type';

/** 菜单页面的打开方式：系统页面、新窗口外链、系统内嵌页面。 */
export type MenuPageMode = 'iframe' | 'link' | 'page';

export function menuPageMode(record?: Pick<MenuApi.Item, 'iframeSrc' | 'link'>): MenuPageMode {
  if (record?.link) return 'link';
  if (record?.iframeSrc) return 'iframe';
  return 'page';
}

/** 只保留当前打开方式用到的字段，避免后端收到互相矛盾的配置。 */
export function menuEditPayload(form: MenuApi.EditParams, mode: MenuPageMode): MenuApi.EditParams {
  if (form.type !== MENU_TYPE.menu) return { ...form, iframeSrc: '', keepAlive: false, link: '' };
  if (mode === 'link') return { ...form, component: '', iframeSrc: '', keepAlive: false };
  if (mode === 'iframe') return { ...form, component: '', link: '' };
  return { ...form, iframeSrc: '', link: '' };
}

const WEB_ADDRESS = /^https?:\/\/[^\s/]+/i;

/** 与服务端一致，只接受 http(s) 开头的完整地址。 */
export function isWebAddress(value: string): boolean {
  return WEB_ADDRESS.test(value.trim());
}
