import { requestClient } from '#/api/request';

export namespace ServerApi {
  export interface OsInfo {
    hostname: string;
    os: string;
    arch: string;
  }
  export interface RuntimeInfo {
    /** Server 发布版本、提交哈希、构建时间（UTC），构建时注入；本地未注入时为 dev */
    version: string;
    commit: string;
    buildTime: string;
    goVersion: string;
    goroutineNum: number;
    cpuNum: number;
    uptime: number;
  }
  export interface MemoryInfo {
    alloc: number;
    totalAlloc: number;
    sys: number;
    numGC: number;
  }
  export interface CpuInfo {
    available: boolean;
    usagePercent: number;
    userSeconds: number;
    systemSeconds: number;
  }
  export interface DiskInfo {
    available: boolean;
    total: number;
    used: number;
    free: number;
    message: string;
  }
  export interface NetworkInfo {
    available: boolean;
    receivedBytes: number;
    sentBytes: number;
    message: string;
  }
  export interface DatabaseInfo {
    available: boolean;
    openConnections: number;
    inUse: number;
    idle: number;
    waitCount: number;
    waitDurationMs: number;
    maxOpen: number;
    message: string;
  }
  export interface RedisInfo {
    available: boolean;
    latencyMs: number;
    message: string;
  }
  export interface SlowRequestItem {
    method: string;
    url: string;
    status: number;
    duration: number;
    username: string;
    createdAt: string;
  }
  export interface SlowRequestInfo {
    available: boolean;
    thresholdMs: number;
    count: number;
    items: SlowRequestItem[];
    message: string;
  }
  export interface ServerInfo {
    os: OsInfo;
    runtime: RuntimeInfo;
    memory: MemoryInfo;
    cpu: CpuInfo;
    disk: DiskInfo;
    network: NetworkInfo;
    database: DatabaseInfo;
    redis: RedisInfo;
    slowRequests: SlowRequestInfo;
  }
}

/** 获取服务器监控信息 */
export async function getServerInfoApi() {
  return requestClient.get<ServerApi.ServerInfo>('/admin/monitor/info');
}
