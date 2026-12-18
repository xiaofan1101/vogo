/** 后端统一响应里的业务错误码（`code` 字段）；取不到时返回 undefined。 */
export function responseErrorCode(error: unknown): number | undefined {
  const code = (error as undefined | { response?: { data?: { code?: unknown } } })?.response?.data
    ?.code;
  return typeof code === 'number' ? code : undefined;
}

/** 租户要求开启二次验证而当前账号还没绑定（后端 consts.CodeMfaSetupRequired）：只放行绑定需要的接口。 */
export const MFA_SETUP_REQUIRED_CODE = 30_009;

/** 受保护的管理员账号操作需要操作人输入自己的验证器动态码。 */
export const STEP_UP_REQUIRED_CODE = 30_010;
/** 操作人未绑定验证器或二次验证服务不可用。 */
export const STEP_UP_MFA_REQUIRED_CODE = 30_011;
export const STEP_UP_NOT_ENABLED_REASON = 'auth.step_up_mfa_not_enabled';

/** 用户取消或复核提交失败。只保留冲突判断用的错误码，避免表单接触带凭据的请求配置。 */
export class StepUpInterrupted extends Error {
  readonly code: number | undefined;
  readonly status: number | undefined;

  constructor(error: unknown) {
    super('StepUpInterrupted');
    this.code = responseErrorCode(error);
    this.status = (error as { response?: { status?: number } })?.response?.status;
  }
}

/** 后端统一响应里的报错编码（`reason` 字段）；取不到时返回 undefined。 */
export function responseErrorReason(error: unknown): string | undefined {
  const reason = (error as undefined | { response?: { data?: { reason?: unknown } } })?.response
    ?.data?.reason;
  return typeof reason === 'string' ? reason : undefined;
}

/** 租户维护中，只能查看、不能修改（后端 tenancy.tenant_in_maintenance）。 */
export const TENANT_MAINTENANCE_REASON = 'tenancy.tenant_in_maintenance';
