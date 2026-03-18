import { requestClient } from "#/api/request";

export namespace ServerApi {
  export interface OsInfo {
    hostname: string;
    os: string;
    arch: string;
  }
  export interface RuntimeInfo {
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
  export interface ServerInfo {
    os: OsInfo;
    runtime: RuntimeInfo;
    memory: MemoryInfo;
  }
}

/** 获取服务器监控信息 */
export async function getServerInfoApi() {
  return requestClient.get<ServerApi.ServerInfo>("/admin/monitor/info");
}
