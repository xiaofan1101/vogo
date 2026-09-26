import type { ShallowRef } from 'vue';

import type { MonitorOperationsApi } from '#/api/monitor/operations';

import { computed, onScopeDispose, shallowRef } from 'vue';

import { useAccess } from '@vben/access';

import {
  getAlertIncidentListApi,
  getHostTrendApi,
  getMonitorOverviewApi,
  getRequestModulesApi,
  getRequestTrendApi,
} from '#/api/monitor/operations';

import { recentIncidents } from './data';

export interface PanelState<T> {
  data?: T;
  loading: boolean;
  failed: boolean;
}

const emptyPanel = <T>(): PanelState<T> => ({ loading: false, failed: false });

export function useMonitorDashboard() {
  const { hasAccessByCodes } = useAccess();
  const canView = computed(() => hasAccessByCodes(['monitor:overview:view']));
  const canRequests = computed(() => canView.value && hasAccessByCodes(['monitor:request:view']));
  const canAlerts = computed(() => canView.value && hasAccessByCodes(['monitor:alert:list']));
  const canAcknowledge = computed(
    () => canAlerts.value && hasAccessByCodes(['monitor:alert:acknowledge']),
  );
  const canServer = computed(() => hasAccessByCodes(['monitor:server:view']));
  const overview = shallowRef(emptyPanel<MonitorOperationsApi.Overview>());
  const trend = shallowRef(emptyPanel<MonitorOperationsApi.RequestTrendItem[]>());
  const modules = shallowRef(emptyPanel<MonitorOperationsApi.ModuleItem[]>());
  const hosts = shallowRef(emptyPanel<MonitorOperationsApi.HostTrendItem[]>());
  const alerts = shallowRef(emptyPanel<MonitorOperationsApi.AlertIncidentItem[]>());
  const refreshedAt = shallowRef<number>();
  let generation = 0;
  onScopeDispose(() => generation++);

  async function load(range: MonitorOperationsApi.TimeRange) {
    const requestGeneration = ++generation;
    refreshedAt.value = undefined;
    async function panel<T>(target: ShallowRef<PanelState<T>>, fetcher?: () => Promise<T>) {
      target.value = { loading: !!fetcher, failed: false };
      if (!fetcher) return;
      try {
        const data = await fetcher();
        if (requestGeneration === generation)
          target.value = { data, loading: false, failed: false };
      } catch {
        // The request client reports the API failure. Keep other panels usable and do not show a false zero.
        if (requestGeneration === generation) target.value = { loading: false, failed: true };
      }
    }
    await Promise.all([
      panel(overview, canView.value ? () => getMonitorOverviewApi(range) : undefined),
      panel(
        trend,
        canRequests.value
          ? async () => {
              const response = await getRequestTrendApi(range);
              return response.items;
            }
          : undefined,
      ),
      panel(
        modules,
        canRequests.value
          ? async () => {
              const response = await getRequestModulesApi(range);
              return response.items;
            }
          : undefined,
      ),
      panel(
        hosts,
        canView.value
          ? async () => {
              const response = await getHostTrendApi('1h');
              return response.items;
            }
          : undefined,
      ),
      panel(
        alerts,
        canAlerts.value
          ? async () => {
              const results = await Promise.all(
                ['firing', 'acknowledged', 'resolved'].map((status) =>
                  getAlertIncidentListApi({ status, page: 1, pageSize: 3 }),
                ),
              );
              return recentIncidents(results.flatMap((result) => result.items));
            }
          : undefined,
      ),
    ]);
    if (requestGeneration === generation) refreshedAt.value = Date.now();
  }

  const loading = computed(() =>
    [overview, trend, modules, hosts, alerts].some((panel) => panel.value.loading),
  );
  return {
    overview,
    trend,
    modules,
    hosts,
    alerts,
    canView,
    canRequests,
    canAlerts,
    canAcknowledge,
    canServer,
    refreshedAt,
    loading,
    load,
  };
}
