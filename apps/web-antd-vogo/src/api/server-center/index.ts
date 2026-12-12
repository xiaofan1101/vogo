import { requestClient } from '#/api/request';

export namespace ServerCenterApi {
  /** 本地主密钥的身份：当前、历史、后台生成过但没启用、节点上有但不是后台生成的（不能同步） */
  export type MasterKeyRole = 'current' | 'history' | 'unregistered' | 'unused';
  /** 同步结果：已同步、本来就有、失败、10 秒内没回报 */
  export type SyncStatus = 'already' | 'failed' | 'synced' | 'unconfirmed';

  /** 一个 Server 节点：在运行的 Server 进程，或已退出、节点号还没被复用的（online 为 false） */
  export interface ServerNode {
    nodeId: number;
    name: string;
    hostname: string;
    podName: string;
    instanceId: string;
    ip: string;
    version: string;
    commit: string;
    /** 构建时间，UTC RFC3339；不是发布构建时为空 */
    builtAt: string;
    startedAt: string;
    lastRenewAt: string;
    online: boolean;
    /** 处理本次请求的节点 */
    current: boolean;
    /** 最近一次上报时持有的本地主密钥指纹 */
    masterKeys: string[];
    /** 为空表示还没上报过 */
    masterKeysReportedAt: string;
  }

  export interface MasterKey {
    fingerprint: string;
    /** 生成时间，UTC RFC3339，可能为空 */
    generatedAt: string;
    role: MasterKeyRole;
  }

  export interface NodeList {
    items: ServerNode[];
    /** 加密主密钥来源；没配置为空 */
    masterKeyMode: '' | 'kms' | 'local';
    masterKeys: MasterKey[];
  }

  export interface SyncParams {
    fingerprint: string;
    password: string;
    code: string;
  }

  export interface SyncResult {
    nodeId: number;
    name: string;
    status: SyncStatus;
    message: string;
  }
}

/** Server 节点列表和本地主密钥 */
export async function getServerNodesApi() {
  return requestClient.get<ServerCenterApi.NodeList>('/admin/server-center/nodes');
}

/** 把一把本地主密钥同步到缺它的在线 Server 节点 */
export async function syncServerMasterKeyApi(data: ServerCenterApi.SyncParams) {
  return requestClient.post<{ results: ServerCenterApi.SyncResult[] }>(
    '/admin/server-center/nodes/sync-master-key',
    data,
  );
}
