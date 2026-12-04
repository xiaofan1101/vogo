import { requestClient } from '#/api/request';

export namespace TenantPublicApi {
  export interface Config {
    adminEntryEnabled: boolean;
    defaultHomePath: string;
    tenantId: string;
    name: string;
    systemName: string;
    domain: string;
    /** 品牌设置：空表示使用内置值。 */
    logo: string;
    logoDark: string;
    favicon: string;
    primaryColor: string;
    defaultAppearance: string;
    loginSlogan: string;
    loginImage: string;
    /** 页脚信息：版权所有方（未设置时为系统名称）和备案号。 */
    copyrightOwner: string;
    icp: string;
    maintenanceEnabled: boolean;
    maintenanceMessage: string;
    rememberAccountEnabled: boolean;
    /** 租户要求每次后台登录都填图形验证码，登录页一打开就显示 */
    loginCaptchaRequired?: boolean;
  }
}

export async function getTenantPublicConfigApi(params: { host?: string; tenantId?: string }) {
  return requestClient.get<TenantPublicApi.Config>('/tenant/config', { params });
}
