import { requestClient } from '#/api/request';

/**
 * 性能诊断（pprof 按需采集）的接口。Server中心 → Server诊断只采 Server 实例（仅平台），
 * Agent中心 → Agent诊断只采本租户的 Agent；两边接口结构相同，只是地址不同。
 */
export namespace ProfilingApi {
  /** server：Server 实例；agent：本租户的 Agent */
  export type Scope = 'agent' | 'server';
  /** 剖析类型：cpu、mutex、block 按时长采集（共用一个窗口），heap、goroutine 取快照 */
  export type ProfileType = 'block' | 'cpu' | 'goroutine' | 'heap' | 'mutex';
  /** expired 表示等待或采集中的记录过了期限 */
  export type Status = 'collecting' | 'done' | 'expired' | 'failed' | 'pending';

  export interface Target {
    /** Server 是雪花节点编号，Agent 是 Agent 记录编号 */
    id: string;
    name: string;
    detail: string;
    online: boolean;
    /** 处理本次请求的 Server 实例 */
    current: boolean;
  }

  export interface TargetsResult {
    items: Target[];
    profileTypes: ProfileType[];
    minSeconds: number;
    maxSeconds: number;
    /** 默认采集时长 */
    seconds: number;
  }

  /** 一次采集：选中的几种剖析打成一个 zip；时间均为 UTC RFC3339，空字符串表示没有 */
  export interface Item {
    id: string;
    targetId: string;
    targetName: string;
    profileTypes: ProfileType[];
    /** CPU、锁竞争、阻塞共用的采集时长；只选堆内存、协程时为 0 */
    seconds: number;
    status: Status;
    /** 失败原因，已按界面语言翻译 */
    error: string;
    size: number;
    createdByName: string;
    createdAt: string;
    startedAt: string;
    finishedAt: string;
    deadline: string;
    /** 文件清理时间 */
    expiresAt: string;
  }

  export interface CollectParams {
    targetId: string;
    profileTypes: ProfileType[];
    /** CPU、锁竞争、阻塞共用的采集时长（秒），只选堆内存、协程时忽略 */
    seconds: number;
  }

  export interface SampleType {
    type: string;
    unit: string;
  }

  export interface TopItem {
    name: string;
    /** 函数自身的占用 */
    flat: number;
    /** 含它调用的函数在内的占用 */
    cum: number;
  }

  export interface FlameNode {
    name: string;
    value: number;
    children?: FlameNode[];
  }

  export interface Stack {
    count: number;
    /** 从最内层的函数开始，带文件和行号 */
    frames: string[];
  }

  export interface Analysis {
    item: Item;
    profileType: ProfileType;
    sampleTypes: SampleType[];
    sampleIndex: number;
    unit: string;
    total: number;
    durationNanos: number;
    top: TopItem[];
    flame: FlameNode | null;
    stacks: Stack[];
  }
}

const BASE_PATHS: Record<ProfilingApi.Scope, string> = {
  agent: '/admin/agent-manager/profiling',
  server: '/admin/profiling',
};

/** 可以采集的对象和采集参数范围 */
export async function getProfilingTargetsApi(scope: ProfilingApi.Scope) {
  return requestClient.get<ProfilingApi.TargetsResult>(`${BASE_PATHS[scope]}/targets`);
}

/** 采集列表：本租户最近 7 天的采集，按创建时间倒序 */
export async function getProfilingListApi(scope: ProfilingApi.Scope) {
  return requestClient.get<{ items: ProfilingApi.Item[] }>(`${BASE_PATHS[scope]}/list`);
}

/** 发起一次采集 */
export async function collectProfilingApi(
  scope: ProfilingApi.Scope,
  data: ProfilingApi.CollectParams,
) {
  return requestClient.post<{ id: string }>(`${BASE_PATHS[scope]}/collect`, data);
}

/** 解析一次采集里的一种剖析；sampleIndex 为 -1 时用剖析的默认取值 */
export async function getProfilingAnalysisApi(
  scope: ProfilingApi.Scope,
  id: string,
  profileType: ProfilingApi.ProfileType,
  sampleIndex = -1,
) {
  return requestClient.get<ProfilingApi.Analysis>(`${BASE_PATHS[scope]}/analysis`, {
    params: { id, profileType, sampleIndex },
  });
}

/** 下载一次采集的 zip（每种剖析一个 <类型>.pb.gz，go tool pprof 可直接打开） */
export async function downloadProfilingApi(scope: ProfilingApi.Scope, id: string): Promise<Blob> {
  return requestClient.download(`${BASE_PATHS[scope]}/download`, { params: { id } });
}

/** 删除采集，等待中的采集一并撤回 */
export async function deleteProfilingApi(scope: ProfilingApi.Scope, ids: string[]) {
  return requestClient.post(`${BASE_PATHS[scope]}/delete`, { ids });
}
