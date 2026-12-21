<script setup lang="ts">
import type { ModuleSort } from './data';
import type { PanelState } from './use-dashboard';

import type { MonitorOperationsApi } from '#/api/monitor/operations';

import { computed, nextTick, onMounted, ref, shallowRef, watch } from 'vue';
import { useRouter } from 'vue-router';

import { IconifyIcon } from '@vben/icons';
import { formatDate } from '@vben/utils';

import { useIntervalFn, useNow } from '@vueuse/core';
import { message } from 'ant-design-vue';

import { acknowledgeAlertIncidentApi, getAlertIncidentDetailApi } from '#/api/monitor/operations';
import BusinessDataView from '#/components/business-data-view.vue';
import { $t } from '#/locales';
import { withNote } from '#/utils/list-text';

import { canAcknowledgeAlertIncident } from '../alert-incident/status';
import {
  buildTrendPoints,
  formatMetric,
  formatPercent,
  hostSampleState,
  isMetric,
  listedHostSamples,
  sortModules,
  trendStatistics,
} from './data';
import PanelMessage from './panel-message.vue';
import TrendChart from './trend-chart.vue';
import { useMonitorDashboard } from './use-dashboard';

defineOptions({ name: 'MonitorOverview' });
const router = useRouter();
const t = (key: string, values?: Record<string, number | string>) =>
  $t(`monitor-dashboard.${key}`, values ?? {});
const {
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
} = useMonitorDashboard();
const range = ref<MonitorOperationsApi.TimeRange>('24h');
const ranges: MonitorOperationsApi.TimeRange[] = ['1h', '24h', '7d', '30d'];
const sort = ref<ModuleSort>('requestCount');
const expanded = ref(false);
const selectedInstance = ref('');
const now = useNow({ scheduler: (callback) => useIntervalFn(callback, 60_000) });
const summary = computed(() => overview.value.data?.summary);
const statistics = computed(() => trendStatistics(trend.value.data ?? []));
const points = computed(() =>
  buildTrendPoints(trend.value.data ?? [], range.value, overview.value.data),
);
const instances = computed(() => listedHostSamples(hosts.value.data ?? []));
const host = computed(
  () =>
    instances.value.find((item) => item.instanceId === selectedInstance.value) ??
    instances.value[0],
);
const hostState = computed(() => hostSampleState(host.value, now.value.getTime()));
const health = computed(() => {
  if (hosts.value.failed || instances.value.length === 0) return 'unknown';
  const states = instances.value.map((item) => hostSampleState(item, now.value.getTime()));
  if (
    states.includes('unavailable') ||
    instances.value.some(
      (item, index) =>
        states[index] !== 'stale' &&
        (item.databaseAvailable === false || item.redisAvailable === false),
    )
  )
    return 'unavailable';
  if (states.includes('stale')) return 'stale';
  return states.every((state) => state === 'healthy') &&
    instances.value.every((item) => item.databaseAvailable === true && item.redisAvailable === true)
    ? 'healthy'
    : 'unknown';
});
const healthTitle = computed(() =>
  t(
    {
      healthy: 'healthHealthy',
      unavailable: 'healthUnavailable',
      stale: 'healthStale',
      unknown: 'healthUnknown',
    }[health.value],
  ),
);
const healthIcon = computed(() => {
  if (health.value === 'healthy') return 'lucide:circle-check';
  if (health.value === 'unavailable') return 'lucide:triangle-alert';
  return 'lucide:circle-help';
});
const bucket = computed(() => t(`bucket${range.value}`));
const resources = computed(() => [
  { label: 'CPU', value: host.value?.cpuPercent },
  { label: t('memory'), value: host.value?.memoryPercent },
  { label: t('disk'), value: host.value?.diskPercent },
]);
function dependency(value: boolean | undefined) {
  if (hostState.value === 'stale') return 'stale';
  if (value === true) return 'healthy';
  if (value === false) return 'unavailable';
  return 'unknown';
}
const dependencies = computed(() => [
  {
    name: 'PostgreSQL',
    icon: 'lucide:database',
    status: dependency(host.value?.databaseAvailable),
  },
  { name: 'Redis', icon: 'lucide:layers', status: dependency(host.value?.redisAvailable) },
]);
const cards = computed(() => [
  {
    key: 'requests',
    label: t('requests'),
    icon: 'lucide:activity',
    value: formatMetric(summary.value?.requestCount),
    unit: '',
    note: canRequests.value
      ? t('peak', { count: formatMetric(statistics.value.peak), bucket: bucket.value })
      : '',
  },
  {
    key: 'errors',
    label: $t('operations.monitor.errorRate'),
    icon: 'lucide:circle-alert',
    value: formatPercent(summary.value?.errorRate).replace('%', ''),
    unit: '%',
    note: canRequests.value
      ? t('errorRequests', { count: formatMetric(statistics.value.errors) })
      : '',
  },
  {
    key: 'p95',
    label: t('latency'),
    icon: 'lucide:timer',
    value: formatMetric(summary.value?.requestCount ? summary.value.p95Ms : undefined, 1),
    unit: 'ms',
    note: canRequests.value
      ? t('average', { value: formatMetric(statistics.value.average, 1) })
      : '',
  },
  {
    key: 'slow',
    label: t('slowRequests'),
    icon: 'lucide:gauge',
    value: formatMetric(summary.value?.slowCount),
    unit: '',
    note: t('slowShare', {
      value: formatPercent(
        summary.value && summary.value.requestCount > 0 && isMetric(summary.value.slowCount)
          ? (summary.value.slowCount / summary.value.requestCount) * 100
          : undefined,
      ),
    }),
  },
]);
const activities = computed(() => [
  { label: t('activeMembers'), icon: 'lucide:users', value: summary.value?.activeMemberCount },
  { label: t('onlineAdmins'), icon: 'lucide:monitor', value: summary.value?.onlineAdminCount },
  { label: t('pendingTasks'), icon: 'lucide:list-todo', value: summary.value?.pendingTaskCount },
  { label: t('dropped'), icon: 'lucide:database-zap', value: summary.value?.telemetryDropped },
]);
const sortedModules = computed(() => sortModules(modules.value.data ?? [], sort.value));
const visibleModules = computed(() =>
  expanded.value ? sortedModules.value : sortedModules.value.slice(0, 5),
);
const maximumVolume = computed(() =>
  Math.max(
    1,
    ...(modules.value.data ?? []).map((item) =>
      isMetric(item.requestCount) ? item.requestCount : 0,
    ),
  ),
);
const moduleLabels = new Set([
  'auth',
  'config',
  'dashboard',
  'dept',
  'dict-type',
  'flow-center',
  'identity-source',
  'member',
  'menu',
  'monitor',
  'notice',
  'post',
  'role',
  'tenant',
  'user',
]);
const moduleName = (name: string) => (moduleLabels.has(name) ? t(`moduleNames.${name}`) : name);
const moduleIcons: Record<string, string> = {
  auth: 'shield-check',
  dept: 'network',
  member: 'users',
  menu: 'panels-top-left',
  role: 'contact',
  'flow-center': 'workflow',
  notice: 'bell',
  user: 'user-round',
  config: 'settings',
};
function time(value: number | string | undefined, short = false) {
  if (value === undefined || !Number.isFinite(new Date(value).getTime())) return '—';
  // 按界面时区显示，与其他页面的 formatDateTime 一致。
  return formatDate(value, short ? 'HH:mm:ss' : 'MM-DD HH:mm');
}
const incidentStatus = (status?: string) =>
  ['acknowledged', 'firing', 'resolved'].includes(status ?? '')
    ? t(status ?? 'unknown')
    : t('unknown');
type Detail =
  | { id: string; kind: 'incident' }
  | { item: MonitorOperationsApi.ModuleItem; kind: 'module' }
  | { kind: 'host' };
const detail = shallowRef<Detail>();
const detailElement = ref<HTMLElement>();
const incident = shallowRef<PanelState<MonitorOperationsApi.AlertIncidentItem>>({
  loading: false,
  failed: false,
});
const acknowledging = ref(false);
let detailRevision = 0;
const detailTitle = computed(() =>
  detail.value?.kind === 'module'
    ? t('moduleDetail', { name: moduleName(detail.value.item.module) })
    : t(detail.value?.kind === 'host' ? 'hostDetail' : 'eventDetail'),
);
const detailFields = computed(() => {
  if (detail.value?.kind === 'module') {
    const item = detail.value.item;
    return [
      [t('module'), item.module],
      [t('requests'), formatMetric(item.requestCount)],
      [t('errorCount'), formatMetric(item.errorCount)],
      [$t('operations.monitor.errorRate'), formatPercent(item.errorRate)],
      [
        $t('operations.monitor.average'),
        `${formatMetric(item.requestCount > 0 ? item.averageMs : undefined, 1)} ms`,
      ],
      [t('latency'), `${formatMetric(item.requestCount > 0 ? item.p95Ms : undefined, 1)} ms`],
    ];
  }
  if (detail.value?.kind === 'host')
    return [
      [t('instance'), host.value?.instanceId ?? '—'],
      [t('sampleTime'), time(host.value?.at)],
      [t('hostSample'), t(hostState.value)],
      [t('processCpu'), formatPercent(host.value?.processCpuPercent)],
      [
        t('processMemory'),
        `${formatMetric(isMetric(host.value?.processMemory) ? host.value.processMemory / 1024 / 1024 : undefined, 1)} MiB`,
      ],
      ...dependencies.value.map((item) => [item.name, t(item.status)]),
    ];
  const item = incident.value.data;
  return [
    [t('eventMetric'), item?.metric ?? '—'],
    [$t('operations.common.status'), incidentStatus(item?.status)],
    [t('current'), formatMetric(item?.currentValue, 2)],
    [t('threshold'), formatMetric(item?.thresholdValue, 2)],
    [t('occurrences'), formatMetric(item?.occurrenceCount)],
    [t('startedAt'), time(item?.startedAt)],
    [t('lastSeen'), time(item?.lastSeenAt)],
  ];
});
async function focusDetail() {
  await nextTick();
  detailElement.value?.focus({ preventScroll: true });
  detailElement.value?.scrollIntoView?.({ block: 'nearest' });
}
function closeDetail() {
  detailRevision++;
  detail.value = undefined;
}
function showModule(item: MonitorOperationsApi.ModuleItem) {
  detailRevision++;
  detail.value = { kind: 'module', item };
  void focusDetail();
}
function showHost() {
  detailRevision++;
  detail.value = { kind: 'host' };
  void focusDetail();
}
async function showIncident(id: string) {
  if (!canAlerts.value) return;
  const revision = ++detailRevision;
  detail.value = { kind: 'incident', id };
  incident.value = { loading: true, failed: false };
  void focusDetail();
  try {
    const response = await getAlertIncidentDetailApi(id);
    if (revision === detailRevision)
      incident.value = { data: response.item, loading: false, failed: false };
  } catch {
    if (revision === detailRevision) incident.value = { loading: false, failed: true };
  }
}
async function acknowledge() {
  const item = incident.value.data;
  if (
    !canAcknowledge.value ||
    !item ||
    !canAcknowledgeAlertIncident(item.status) ||
    acknowledging.value
  )
    return;
  acknowledging.value = true;
  try {
    await acknowledgeAlertIncidentApi([item.id]);
    message.success(t('acknowledgedSuccess'));
    // Acknowledged incidents remain active until resolved. Refresh authoritative counts and status.
    await load(range.value);
    if (detail.value?.kind === 'incident' && detail.value.id === item.id)
      await showIncident(item.id);
  } catch {
    /* API client displays the failure; do not apply optimistic state. */
  } finally {
    acknowledging.value = false;
  }
}
function refresh() {
  closeDetail();
  return load(range.value);
}
watch(range, () => {
  expanded.value = false;
  void refresh();
});
onMounted(refresh);
</script>

<template>
  <BusinessDataView
    v-if="canView"
    :description="t('subtitle')"
    :title="$t('operations.monitor.overviewTitle')"
  >
    <template #extra>
      <a-select
        v-model:value="range"
        :aria-label="t('rangeLabel')"
        class="monitor-range"
        :options="ranges.map((value) => ({ value, label: t(`range${value}`) }))"
      />
      <a-button :loading="loading" @click="refresh()">{{ $t('common.refresh') }}</a-button>
    </template>
    <div class="monitor-dashboard">
      <div class="monitor-body">
        <div class="monitor-statebar" role="status">
          <span class="monitor-state-title"
            ><IconifyIcon
              :icon="hosts.loading ? 'lucide:loader-circle' : healthIcon"
              :class="`state-${health}`"
            />{{ hosts.loading ? t('loading') : healthTitle }}</span
          >
          <span v-if="instances.length" class="monitor-state-note">{{
            t('healthNote', { count: instances.length })
          }}</span>
          <component
            :is="canAlerts ? 'button' : 'span'"
            type="button"
            class="monitor-alert-badge"
            :class="{ 'has-alerts': (summary?.firingAlertCount ?? 0) > 0 }"
            @click="canAlerts && router.push({ name: 'MonitorAlertIncident' })"
          >
            <IconifyIcon
              :icon="(summary?.firingAlertCount ?? 0) > 0 ? 'lucide:triangle-alert' : 'lucide:bell'"
            />
            {{
              isMetric(summary?.firingAlertCount)
                ? summary.firingAlertCount > 0
                  ? t('activeAlerts', { count: summary.firingAlertCount })
                  : t('noActiveAlerts')
                : t('alertCountUnknown')
            }}
            <IconifyIcon v-if="canAlerts" icon="lucide:chevron-right" />
          </component>
        </div>
        <section
          v-if="detail"
          ref="detailElement"
          class="monitor-detail"
          tabindex="-1"
          :aria-label="detailTitle"
        >
          <div class="monitor-detail-head">
            <h2>{{ detailTitle }}</h2>
            <button
              type="button"
              class="monitor-icon-button"
              :aria-label="t('closeDetail')"
              @click="closeDetail"
            >
              <IconifyIcon icon="lucide:x" />
            </button>
          </div>
          <PanelMessage
            v-if="detail.kind === 'incident' && (incident.loading || incident.failed)"
            :loading="incident.loading"
            :failed="incident.failed"
            @retry="showIncident(detail.id)"
          />
          <template v-else>
            <p v-if="detail.kind === 'incident' && incident.data" class="monitor-detail-summary">
              {{ incident.data.ruleName || t('eventFallback')
              }}<span v-if="incident.data.summary"> · {{ incident.data.summary }}</span>
            </p>
            <dl class="monitor-detail-grid">
              <div v-for="(field, index) in detailFields" :key="index">
                <dt>{{ field[0] }}</dt>
                <dd>{{ field[1] }}</dd>
              </div>
            </dl>
            <div
              v-if="
                detail.kind === 'module' ||
                (detail.kind === 'host' && canServer) ||
                (detail.kind === 'incident' &&
                  canAcknowledge &&
                  canAcknowledgeAlertIncident(incident.data?.status ?? ''))
              "
              class="monitor-detail-actions"
            >
              <a-button
                v-if="detail.kind === 'incident'"
                type="primary"
                size="small"
                :loading="acknowledging"
                @click="acknowledge"
              >
                {{ t('acknowledge') }}
              </a-button>
              <button
                v-else
                type="button"
                class="monitor-link"
                @click="
                  router.push({ name: detail.kind === 'host' ? 'ServerMonitor' : 'MonitorRequest' })
                "
              >
                {{ t(detail.kind === 'host' ? 'serverMonitor' : 'requestAnalysis')
                }}<IconifyIcon icon="lucide:arrow-up-right" />
              </button>
            </div>
          </template>
        </section>
        <div v-if="overview.failed" class="monitor-overview-error" role="alert">
          <IconifyIcon icon="lucide:cloud-off" />{{ t('overviewFailed')
          }}<button type="button" class="monitor-link" @click="refresh()">{{ t('retry') }}</button>
        </div>
        <section
          class="monitor-metrics"
          :aria-label="t('metricsLabel')"
          :aria-busy="overview.loading"
        >
          <article
            v-for="card in cards"
            :key="card.key"
            class="monitor-metric"
            :data-metric="card.key"
          >
            <div class="monitor-metric-label">
              {{ card.label }}<IconifyIcon :icon="card.icon" aria-hidden="true" />
            </div>
            <div class="monitor-value" :class="{ 'is-loading': overview.loading }">
              {{ card.value }}<span v-if="card.unit" class="monitor-unit">{{ card.unit }}</span>
            </div>
            <p class="monitor-metric-foot">{{ card.note || '\u00a0' }}</p>
            <TrendChart
              v-if="card.key === 'requests' && points.length"
              :points="points"
              :range="range"
              compact
              class="monitor-spark"
            />
          </article>
        </section>
        <div class="monitor-grid">
          <section class="monitor-panel">
            <div class="monitor-panel-head">
              <div>
                <h2>{{ t('trendTitle') }}</h2>
                <p class="monitor-caption">{{ t('trendCaption', { bucket }) }}</p>
              </div>
              <div class="monitor-legend">
                <span><i class="monitor-dot request-dot"></i>{{ t('requestLegend') }}</span
                ><span><i class="monitor-dot latency-dot"></i>{{ t('latencyLegend') }}</span>
              </div>
            </div>
            <PanelMessage
              v-if="!canRequests || trend.loading || trend.failed || !points.length"
              :denied="!canRequests"
              :loading="trend.loading"
              :failed="trend.failed"
              @retry="refresh()"
            />
            <TrendChart v-else :points="points" :range="range" class="monitor-chart" />
            <div class="monitor-chart-footer">
              <span>{{ t('trendHint') }}</span
              ><span v-if="refreshedAt">{{
                t('updatedAt', { time: time(refreshedAt, true) })
              }}</span>
            </div>
          </section>
          <section class="monitor-panel">
            <div class="monitor-panel-head">
              <div>
                <h2>{{ t('hostTitle') }}</h2>
                <p class="monitor-caption">{{ t('hostCaption') }}</p>
              </div>
              <a-tooltip :title="t('hostFreshness')">
                <button type="button" class="monitor-icon-button" :aria-label="t('hostFreshness')">
                  <IconifyIcon icon="lucide:info" />
                </button>
              </a-tooltip>
            </div>
            <PanelMessage
              v-if="hosts.loading || hosts.failed || !host"
              :loading="hosts.loading"
              :failed="hosts.failed"
              @retry="refresh()"
            />
            <template v-else>
              <div class="monitor-health-body">
                <div class="monitor-host">
                  <span class="monitor-host-label"
                    ><IconifyIcon icon="lucide:server" /><a-select
                      v-if="instances.length > 1"
                      :value="host.instanceId"
                      :aria-label="t('instance')"
                      size="small"
                      :options="
                        instances.map((item) => ({
                          value: item.instanceId,
                          label: item.instanceId,
                        }))
                      "
                      @change="(value: string) => (selectedInstance = value)"
                    /><span v-else class="monitor-host-name" :title="host.instanceId">{{
                      host.instanceId
                    }}</span></span
                  ><span class="monitor-status" :class="`state-${hostState}`"
                    ><i class="monitor-dot"></i>{{ t(hostState) }}</span
                  >
                </div>
                <div v-for="resource in resources" :key="resource.label" class="monitor-resource">
                  <span>{{ resource.label }}</span>
                  <div class="monitor-track" aria-hidden="true">
                    <span
                      :style="{
                        width: `${isMetric(resource.value) ? Math.min(100, resource.value) : 0}%`,
                      }"
                    ></span>
                  </div>
                  <span>{{
                    isMetric(resource.value) ? `${formatMetric(resource.value, 1)}%` : '—'
                  }}</span>
                </div>
                <div class="monitor-dependencies">
                  <div v-for="item in dependencies" :key="item.name" class="monitor-dependency">
                    <IconifyIcon :icon="item.icon" />
                    <div>
                      <p>{{ item.name }}</p>
                      <span class="monitor-status" :class="`state-${item.status}`"
                        ><i class="monitor-dot"></i>{{ t(item.status) }}</span
                      >
                    </div>
                  </div>
                </div>
              </div>
              <div class="monitor-panel-foot">
                <span :title="time(host.at)">{{ time(host.at, true) }}</span
                ><button type="button" class="monitor-link" @click="showHost">
                  {{ t('viewResources') }}<IconifyIcon icon="lucide:arrow-up-right" />
                </button>
              </div>
            </template>
          </section>
        </div>
        <div class="monitor-grid">
          <section class="monitor-panel">
            <div class="monitor-panel-head">
              <div>
                <h2>{{ t('modulesTitle') }}</h2>
                <p class="monitor-caption">{{ t('modulesCaption') }}</p>
              </div>
              <a-select
                v-if="canRequests"
                v-model:value="sort"
                :aria-label="t('sortLabel')"
                class="monitor-sort"
                :options="[
                  { value: 'requestCount', label: t('sortRequests') },
                  { value: 'p95Ms', label: t('sortLatency') },
                  { value: 'errorRate', label: t('sortErrors') },
                ]"
              />
            </div>
            <PanelMessage
              v-if="!canRequests || modules.loading || modules.failed || !sortedModules.length"
              :denied="!canRequests"
              :loading="modules.loading"
              :failed="modules.failed"
              :empty-text="t('noRequests')"
              @retry="refresh()"
            />
            <template v-else>
              <div class="monitor-table-wrap">
                <table v-resizable-columns class="monitor-table">
                  <thead>
                    <tr>
                      <th scope="col">{{ t('module') }}</th>
                      <th scope="col">{{ t('requestLegend') }}</th>
                      <th scope="col">{{ $t('operations.monitor.errorRate') }}</th>
                      <th scope="col">{{ t('latencyLegend') }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="item in visibleModules" :key="item.module">
                      <td>
                        <button
                          type="button"
                          class="monitor-module-button"
                          :title="
                            moduleName(item.module) === item.module
                              ? item.module
                              : withNote(moduleName(item.module), item.module)
                          "
                          @click="showModule(item)"
                        >
                          <span class="monitor-module-icon"
                            ><IconifyIcon
                              :icon="`lucide:${moduleIcons[item.module] ?? 'box'}`" /></span
                          ><span class="min-w-0 truncate"
                            >{{ moduleName(item.module)
                            }}<small v-if="moduleName(item.module) !== item.module">{{
                              item.module
                            }}</small></span
                          >
                        </button>
                      </td>
                      <td>
                        <div class="monitor-volume">
                          <span>{{ formatMetric(item.requestCount) }}</span
                          ><span class="monitor-volume-bar" aria-hidden="true"
                            ><i
                              :style="{
                                width: `${isMetric(item.requestCount) ? (item.requestCount / maximumVolume) * 100 : 0}%`,
                              }"
                            ></i
                          ></span>
                        </div>
                      </td>
                      <td>{{ formatPercent(item.errorRate) }}</td>
                      <td>
                        {{ formatMetric(item.requestCount > 0 ? item.p95Ms : undefined, 1) }}
                        <span class="monitor-ms">ms</span>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <div class="monitor-panel-foot">
                <span>{{
                  t('moduleScope', { visible: visibleModules.length, total: sortedModules.length })
                }}</span
                ><button
                  v-if="sortedModules.length > 5"
                  type="button"
                  class="monitor-link"
                  :aria-expanded="expanded"
                  @click="expanded = !expanded"
                >
                  {{ t(expanded ? 'collapse' : 'expand')
                  }}<IconifyIcon :icon="expanded ? 'lucide:chevron-up' : 'lucide:chevron-down'" />
                </button>
              </div>
            </template>
          </section>
          <section class="monitor-panel">
            <div class="monitor-panel-head">
              <div>
                <h2>{{ t('eventsTitle') }}</h2>
                <p class="monitor-caption">{{ t('eventsCaption') }}</p>
              </div>
              <button
                v-if="canAlerts"
                type="button"
                class="monitor-link"
                @click="router.push({ name: 'MonitorAlertIncident' })"
              >
                {{ t('allEvents') }}<IconifyIcon icon="lucide:arrow-up-right" />
              </button>
            </div>
            <PanelMessage
              v-if="!canAlerts || alerts.loading || alerts.failed || !alerts.data?.length"
              :denied="!canAlerts"
              :loading="alerts.loading"
              :failed="alerts.failed"
              :empty-text="t('noEvents')"
              @retry="refresh()"
            />
            <div v-else class="monitor-events">
              <article v-for="item in alerts.data" :key="item.id" class="monitor-event">
                <span class="monitor-event-symbol" :class="`event-${item.status}`"
                  ><IconifyIcon
                    :icon="item.status === 'resolved' ? 'lucide:check' : 'lucide:triangle-alert'"
                /></span>
                <div class="monitor-event-body">
                  <button
                    type="button"
                    class="monitor-event-title"
                    :title="item.ruleName || t('eventFallback')"
                    @click="showIncident(item.id)"
                  >
                    {{ item.ruleName || t('eventFallback') }}
                  </button>
                  <p v-if="item.summary" class="monitor-event-note" :title="item.summary">
                    {{ item.summary }}
                  </p>
                  <div class="monitor-event-bottom">
                    <span>{{ time(item.lastSeenAt || item.createdAt) }}</span
                    ><span class="monitor-tag" :class="`event-${item.status}`">{{
                      incidentStatus(item.status)
                    }}</span>
                  </div>
                </div>
              </article>
            </div>
          </section>
        </div>
        <section class="monitor-activity" :aria-label="t('summaryLabel')">
          <div v-for="item in activities" :key="item.label" class="monitor-activity-item">
            <IconifyIcon :icon="item.icon" aria-hidden="true" /><span>{{ item.label }}</span
            ><strong>{{ formatMetric(item.value) }}</strong>
          </div>
        </section>
      </div>
    </div>
  </BusinessDataView>
</template>

<style scoped src="./overview.css"></style>
