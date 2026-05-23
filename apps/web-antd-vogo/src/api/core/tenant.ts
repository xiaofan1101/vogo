import { requestClient } from "#/api/request";

export namespace TenantPublicApi {
  export interface Config {
    adminEntryEnabled: boolean;
    defaultHomePath: string;
    tenantId: string;
    name: string;
    systemName: string;
    domain: string;
    loginCaptchaEnabled: boolean;
    logo: string;
    maintenanceEnabled: boolean;
    maintenanceMessage: string;
    rememberAccountEnabled: boolean;
    theme: Record<string, string>;
  }
}

export async function getTenantPublicConfigApi(params: { host?: string; tenantId?: string }) {
  return requestClient.get<TenantPublicApi.Config>("/tenant/config", { params });
}
