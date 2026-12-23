import type { AgentManagerApi } from '#/api/agent-manager';

/** 节点运行状态的标签颜色。 */
export const NODE_STATUS_COLORS: Record<AgentManagerApi.NodeStatus, string> = {
  disabled: 'default',
  draining: 'orange',
  offline: 'default',
  online: 'green',
  pending: 'blue',
  revoked: 'red',
};
