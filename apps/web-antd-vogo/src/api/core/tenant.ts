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
    maintenanceEnabled: boolean;
    maintenanceMessage: string;
    rememberAccountEnabled: boolean;
  }
}

export async function getTenantPublicConfigApi(params: { host?: string; tenantId?: string }) {
  return requestClient.get<TenantPublicApi.Config>('/tenant/config', { params });
}
