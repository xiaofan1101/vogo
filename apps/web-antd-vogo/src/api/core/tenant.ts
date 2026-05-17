import { requestClient } from "#/api/request";

export namespace TenantPublicApi {
  export interface Config {
    tenantId: string;
    name: string;
    systemName: string;
    domain: string;
    logo: string;
    theme: Record<string, string>;
  }
}

export async function getTenantPublicConfigApi(params: { host?: string; tenantId?: string }) {
  return requestClient.get<TenantPublicApi.Config>("/common/tenant/config", { params });
}
