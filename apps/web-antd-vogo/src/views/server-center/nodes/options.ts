import type { ServerCenterApi } from '#/api/server-center';

import { formatDateTime } from '@vben/utils';

import { $t } from '#/locales';
import { agentGatewayReasonText } from '#/utils/agent-gateway-reason';

export const SERVER_NODE_SYNC_CODE = 'server-center:node:sync-master-key';

export function t(key: string, params?: Record<string, unknown>): string {
  return params ? $t(`server-center.nodes.${key}`, params) : $t(`server-center.nodes.${key}`);
}

/** 接口返回 UTC 时间，按账号时区显示；空值显示破折号。 */
export function formatTime(value: string): string {
  return value ? formatDateTime(value) : '—';
}

export const SYNC_STATUS_COLORS: Record<ServerCenterApi.SyncStatus, string> = {
  already: 'default',
  failed: 'red',
  synced: 'green',
  unconfirmed: 'orange',
};

/**
 * 一台节点的本地主密钥状态：
 * notNeeded 用外部 KMS、没有要同步的本地主密钥；none 还没有本地主密钥；offline 离线；notReported 还没上报；
 * complete 齐全；missingCurrent 缺当前主密钥；missingHistory 缺历史主密钥；missingUnused 只缺后台生成、还没启用的。
 */
export type NodeKeyState =
  | 'complete'
  | 'missingCurrent'
  | 'missingHistory'
  | 'missingUnused'
  | 'none'
  | 'notNeeded'
  | 'notReported'
  | 'offline';

export interface NodeKeyStatus {
  state: NodeKeyState;
  /** 这台节点缺的、可以同步的主密钥 */
  missing: ServerCenterApi.MasterKey[];
}

export const NODE_KEY_STATE_COLORS: Partial<Record<NodeKeyState, string>> = {
  complete: 'green',
  missingCurrent: 'red',
  missingHistory: 'orange',
  missingUnused: 'default',
};

/** 可以同步的本地主密钥：当前、历史和后台生成过的；节点上有但没登记的不能同步。 */
export function syncableKeys(list: ServerCenterApi.NodeList): ServerCenterApi.MasterKey[] {
  return list.masterKeys.filter((key) => key.role !== 'unregistered');
}

/** 一台节点缺哪些可同步的主密钥，以及该怎么显示。 */
export function nodeKeyStatus(
  node: ServerCenterApi.ServerNode,
  list: ServerCenterApi.NodeList,
): NodeKeyStatus {
  const keys = syncableKeys(list);
  if (keys.length === 0) {
    return { missing: [], state: list.masterKeyMode === 'kms' ? 'notNeeded' : 'none' };
  }
  if (!node.online) return { missing: [], state: 'offline' };
  if (!node.masterKeysReportedAt) return { missing: [], state: 'notReported' };
  const missing = keys.filter((key) => !node.masterKeys.includes(key.fingerprint));
  if (missing.some((key) => key.role === 'current')) return { missing, state: 'missingCurrent' };
  if (missing.some((key) => key.role === 'history')) return { missing, state: 'missingHistory' };
  return { missing, state: missing.length > 0 ? 'missingUnused' : 'complete' };
}

/** 状态的文字，例如「缺历史主密钥 2 把」；只数这一类缺的。 */
export function nodeKeyStateText(status: NodeKeyStatus): string {
  const counts: Partial<Record<NodeKeyState, ServerCenterApi.MasterKeyRole>> = {
    missingHistory: 'history',
    missingUnused: 'unused',
  };
  const role = counts[status.state];
  if (!role) return t(`keyStates.${status.state}`);
  const count = status.missing.filter((key) => key.role === role).length;
  return t(`keyStates.${status.state}`, { count });
}

export interface GatewayStatus {
  color?: string;
  /** 鼠标移上去看到的说明：运行中是监听地址，没在运行是原因 */
  hint?: string;
  text: string;
}

/** 一台节点上 Agent 网关的状态怎么显示；没有颜色的只显示文字。 */
export function gatewayStatus(node: ServerCenterApi.ServerNode): GatewayStatus {
  if (!node.online) return { text: '—' };
  const gateway = node.gateway;
  if (!gateway) return { text: t('gatewayStates.notReported') };
  if (gateway.running) {
    return {
      color: 'green',
      hint: t('gatewayAddress', { address: gateway.address }),
      text: t('gatewayStates.running', { count: gateway.agents }),
    };
  }
  const disabled = gateway.reason === 'gateway_disabled';
  return {
    color: disabled ? 'default' : 'red',
    hint: agentGatewayReasonText(gateway.reason),
    text: t(disabled ? 'gatewayStates.disabled' : 'gatewayStates.stopped'),
  };
}
