import type { EncryptionApi } from './encryption';

import type { MonitorOperationsApi } from '#/api/monitor/operations';
import type { HostDisk } from '#/components/node-resources/types';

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
    /** 最近上报的 Agent 网关状态；离线或还没上报时为空 */
    gateway: AgentGateway | null;
    /** 最近一次主密钥探测；离线时为空 */
    probe: null | Omit<EncryptionApi.NodeProbe, 'name' | 'nodeId'>;
  }

  /** 一台节点最近一条资源样本；available 为 false 表示有的项没采到，原因在 message */
  export interface NodeSample {
    at: string;
    available: boolean;
    cpuPercent: number;
    memoryTotal: number;
    memoryUsed: number;
    memoryPercent: number;
    diskTotal: number;
    diskUsed: number;
    diskPercent: number;
    processCpuPercent: number;
    processMemory: number;
    goroutines: number;
    databaseAvailable: boolean;
    redisAvailable: boolean;
    message: string;
  }

  /** 一个时间段里的峰值；这一段没有完整的样本时各项为空 */
  export interface NodeTrendPoint {
    at: string;
    cpuPercent: null | number;
    memoryPercent: null | number;
    diskPercent: null | number;
    processCpuPercent: null | number;
    processMemory: null | number;
    goroutines: null | number;
  }

  export interface NodeMetrics {
    range: MonitorOperationsApi.TimeRange;
    /** 还没有样本时为空 */
    latest: NodeSample | null;
    items: NodeTrendPoint[];
    /** 节点不在线，或者最近一条样本已经过去太久 */
    stale: boolean;
    disks: HostDisk[];
    /** 磁盘分区的采集时间，还没采到过时为空 */
    disksAt: string;
  }

  /** 正在一台节点上执行的定时任务 */
  export interface RunningTask {
    id: string;
    taskName: string;
    triggerKind: 'manual' | 'retry' | 'scheduled';
    startedAt: string;
    durationMs: number;
  }

  export interface AgentGateway {
    running: boolean;
    /** 没在运行时的原因代码 */
    reason: string;
    address: string;
    /** 连在这个节点上的 Agent 数 */
    agents: number;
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

  /** 同步本地主密钥：all 为 true 时补齐每台在线节点，否则只补 nodeId 这一台 */
  export interface SyncParams {
    nodeId: number;
    all: boolean;
    password: string;
    code: string;
  }

  /** 一台目标节点上一把主密钥的同步结果 */
  export interface SyncResult {
    nodeId: number;
    name: string;
    fingerprint: string;
    status: SyncStatus;
    message: string;
  }
}

/** Server 节点列表和本地主密钥 */
export async function getServerNodesApi() {
  return requestClient.get<ServerCenterApi.NodeList>('/admin/server-center/nodes');
}

/** 一台节点的资源情况；节点号已被新进程接手时后端报错 */
export async function getServerNodeMetricsApi(params: {
  instanceId: string;
  nodeId: number;
  range: MonitorOperationsApi.TimeRange;
}) {
  return requestClient.get<ServerCenterApi.NodeMetrics>('/admin/server-center/nodes/metrics', {
    params,
  });
}

/** 正在一台节点上执行的定时任务；任务中心的任务由 Agent 执行，不在这里 */
export async function getServerNodeRunningTasksApi(params: { instanceId: string; nodeId: number }) {
  return requestClient.get<{ items: ServerCenterApi.RunningTask[] }>(
    '/admin/server-center/nodes/running-tasks',
    { params },
  );
}

/** 把节点缺的当前、历史和后台生成过的本地主密钥同步过去 */
export async function syncServerMasterKeysApi(data: ServerCenterApi.SyncParams) {
  return requestClient.post<{ results: ServerCenterApi.SyncResult[] }>(
    '/admin/server-center/nodes/sync-master-keys',
    data,
  );
}
