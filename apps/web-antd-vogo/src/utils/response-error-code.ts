/** 后端统一响应里的业务错误码（`code` 字段）；取不到时返回 undefined。 */
export function responseErrorCode(error: unknown): number | undefined {
  const code = (error as undefined | { response?: { data?: { code?: unknown } } })?.response?.data
    ?.code;
  return typeof code === 'number' ? code : undefined;
}

/** 租户要求开启二次验证而当前账号还没绑定（后端 consts.CodeMfaSetupRequired）：只放行绑定需要的接口。 */
export const MFA_SETUP_REQUIRED_CODE = 30_009;

/** 后端统一响应里的报错编码（`reason` 字段）；取不到时返回 undefined。 */
export function responseErrorReason(error: unknown): string | undefined {
  const reason = (error as undefined | { response?: { data?: { reason?: unknown } } })?.response
    ?.data?.reason;
  return typeof reason === 'string' ? reason : undefined;
}

/** 租户维护中，只能查看、不能修改（后端 tenancy.tenant_in_maintenance）。 */
export const TENANT_MAINTENANCE_REASON = 'tenancy.tenant_in_maintenance';
