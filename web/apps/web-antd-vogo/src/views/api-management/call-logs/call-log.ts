import type { APICallResult } from '#/api/open-api';

export const CALL_RESULTS: APICallResult[] = ['ok', 'denied', 'limited', 'error'];

/** 后端记录的被拒原因编码，与 openapi.DenyReasons 一一对应。 */
export const CALL_REASONS = [
  'credential_invalid',
  'credential_not_found',
  'tenant_unavailable',
  'token_disabled',
  'token_expired',
  'app_pending',
  'app_disabled',
  'developer_disabled',
  'ip_not_allowed',
  'api_not_registered',
  'api_disabled',
  'api_mode_mismatch',
  'api_not_granted',
  'scope_unavailable',
  'scope_mismatch',
  'rate_limited',
  'quota_exceeded',
] as const;

const resultColors: Record<APICallResult, string> = {
  denied: 'red',
  error: 'volcano',
  limited: 'orange',
  ok: 'green',
};

export function callResultColor(result: APICallResult): string {
  return resultColors[result] ?? 'default';
}
