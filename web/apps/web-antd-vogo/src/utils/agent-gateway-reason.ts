import { $t } from '#/locales';

const AGENT_GATEWAY_REASON_CODES = new Set([
  'certificate_missing',
  'certificate_unavailable',
  'gateway_context_closed',
  'gateway_disabled',
  'gateway_not_initialized',
  'gateway_not_running',
  'gateway_serve_failed',
  'gateway_start_failed',
]);

/** Agent 网关没在运行的原因代码对应的说明；不认识的代码原样带出，便于对照 Server 日志。 */
export function agentGatewayReasonText(reason: string): string {
  const code = /^[a-z0-9_]+$/.test(reason) ? reason : 'unknown';
  return AGENT_GATEWAY_REASON_CODES.has(code)
    ? $t(`agent-manager.gatewayCertificate.reasons.${code}`)
    : $t('agent-manager.gatewayCertificate.reasons.unknown', { code });
}
