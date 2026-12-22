import type { APIApp } from '#/api/open-api';

/** 有待审批的应用申请或授权申请。 */
export function hasPendingRequest(app: Pick<APIApp, 'pendingApiCodes'>) {
  return app.pendingApiCodes.length > 0;
}

/** 应用的实际状态文案编码：已启用但有待审批的授权申请时显示「有授权申请」。 */
export function appStateKey(app: Pick<APIApp, 'pendingApiCodes' | 'status'>) {
  if (app.status === 'active' && hasPendingRequest(app)) return 'appStates.requested';
  return `appStates.${app.status}`;
}

const stateColors: Record<string, string> = {
  active: 'green',
  disabled: 'default',
  pending: 'orange',
  rejected: 'red',
};

export function appStateColor(app: Pick<APIApp, 'pendingApiCodes' | 'status'>) {
  if (app.status === 'active' && hasPendingRequest(app)) return 'gold';
  return stateColors[app.status] ?? 'default';
}
