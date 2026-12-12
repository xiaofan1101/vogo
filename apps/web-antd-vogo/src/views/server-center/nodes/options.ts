import type { ServerCenterApi } from '#/api/server-center';

import { formatDateTime } from '@vben/utils';

import { $t } from '#/locales';

export const SERVER_NODE_SYNC_CODE = 'server-center:node:sync-master-key';

export function t(key: string, params?: Record<string, unknown>): string {
  return params ? $t(`server-center.nodes.${key}`, params) : $t(`server-center.nodes.${key}`);
}

/** 接口返回 UTC 时间，按账号时区显示；空值显示破折号。 */
export function formatTime(value: string): string {
  return value ? formatDateTime(value) : '—';
}

export const MASTER_KEY_ROLE_COLORS: Record<ServerCenterApi.MasterKeyRole, string | undefined> = {
  current: 'blue',
  history: 'purple',
  unregistered: 'default',
  unused: undefined,
};

export const SYNC_STATUS_COLORS: Record<ServerCenterApi.SyncStatus, string> = {
  already: 'default',
  failed: 'red',
  synced: 'green',
  unconfirmed: 'orange',
};

/** 当前和历史主密钥每台在线节点都要有；后台生成的、还没启用的缺了不算问题。 */
export function isRequired(role: ServerCenterApi.MasterKeyRole): boolean {
  return role === 'current' || role === 'history';
}

/** 缺这把主密钥的在线节点：节点名加节点号，同一台机器上的几个进程主机名相同时也分得开。 */
export function missingNodes(
  key: ServerCenterApi.MasterKey,
  nodes: readonly ServerCenterApi.ServerNode[],
): string[] {
  return nodes
    .filter((node) => node.online && !node.masterKeys.includes(key.fingerprint))
    .map((node) => `${node.name} #${node.nodeId}`);
}
