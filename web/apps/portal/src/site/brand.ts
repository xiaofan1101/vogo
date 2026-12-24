import type { SiteConfig } from '../api';

const PLATFORM_TENANT = 'default';
const PRODUCT_LOGO = '/site/logo.svg';

type Brand = Pick<SiteConfig, 'favicon' | 'logo' | 'tenantId'>;

/** 产品自己的图标只给平台官网兜底；租户没有上传时返回空，页面用站点名称的首字，不出现别家的标志。 */
function productLogo(site: Brand | undefined): string {
  return site?.tenantId === PLATFORM_TENANT ? PRODUCT_LOGO : '';
}

export function siteLogo(site: Brand | undefined): string {
  return site?.logo || productLogo(site);
}

export function siteFavicon(site: Brand | undefined): string {
  return site?.favicon || siteLogo(site);
}
