import { requestClient } from '#/api/request';

export namespace DashboardApi {
  export interface Overview {
    scope: 'platform' | 'tenant';
    tenantTotal?: number;
    userTotal: number;
    onlineCount: number;
    todayLoginCount: number;
  }
  export interface Trend {
    date: string;
    count: number;
  }
  export interface StatsResult {
    overview: Overview;
    registerTrend: Trend[];
    activeTrend: Trend[];
  }
}

/** 获取 Dashboard 统计数据 */
export async function getDashboardStatsApi() {
  return requestClient.get<DashboardApi.StatsResult>('/admin/dashboard/stats');
}
