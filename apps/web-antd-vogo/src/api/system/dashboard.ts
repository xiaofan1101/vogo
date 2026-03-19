import { requestClient } from "#/api/request";

export namespace DashboardApi {
  export interface Overview {
    tenantTotal: number;
    userTotal: number;
    onlineCount: number;
    todayLoginCount: number;
    todayOperCount: number;
  }
  export interface Trend {
    date: string;
    count: number;
  }
  export interface StatsResult {
    overview: Overview;
    loginTrend: Trend[];
    operTrend: Trend[];
  }
}

/** 获取 Dashboard 统计数据 */
export async function getDashboardStatsApi() {
  return requestClient.get<DashboardApi.StatsResult>("/admin/dashboard/stats");
}
