<script lang="ts" setup>
import type { TrendMetric } from './diagnostic-analysis';

import type { AgentManagerApi } from '#/api/agent-manager';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';
import { formatDateTime } from '@vben/utils';

import { Empty } from 'ant-design-vue';

import {
  AGENT_DIAGNOSTIC_ANALYSIS_LIMIT,
  getAgentDiagnosticAnalysisApi,
  getAgentDiagnosticsApi,
  getAllAgentNodesApi,
  getRuntimeEnvironmentOptionsApi,
} from '#/api/agent-manager';
import BusinessDataView from '#/components/business-data-view.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import ProfilingPanel from '#/components/profiling/profiling-panel.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';

import { buildDiagnosticTrend, evaluateDiagnosticThresholds } from './diagnostic-analysis';

defineOptions({ name: 'AgentDiagnostics' });

interface ComparisonRow {
  environmentName: string;
  latest?: AgentManagerApi.DiagnosticSample;
  nodeId: string;
  nodeName: string;
  sampleCount: number;
  status: 'unavailable' | ReturnType<typeof evaluateDiagnosticThresholds>['status'];
  total: number;
  truncated: boolean;
}

const MAX_COMPARISON_NODES = 5;

/** 页面分两块：运行指标（Agent 定期上报的 CPU、内存等）和性能剖析（按需采集 pprof），各自按权限显示。 */
const { hasAccessByCodes } = useAccess();
const canViewMetrics = computed(() => hasAccessByCodes(['agent-manager:diagnostic:list']));
const canViewProfiling = computed(() => hasAccessByCodes(['agent-manager:profiling:list']));
const activeTab = ref(canViewMetrics.value ? 'metrics' : 'profiling');

const loading = ref(false);
const comparisonLoading = ref(false);
const errorMessage = ref('');
const comparisonError = ref('');
const items = ref<AgentManagerApi.DiagnosticSample[]>([]);
const exportSelection = useTableExportSelection(() => items.value.map((row) => row.id));
const analysisSamples = ref<AgentManagerApi.DiagnosticSample[]>([]);
const analysisTruncated = ref(false);
const comparisonSamples = ref<Record<string, AgentManagerApi.DiagnosticAnalysisResult>>({});
const environments = ref<AgentManagerApi.RuntimeEnvironmentOption[]>([]);
const nodes = ref<AgentManagerApi.AgentNode[]>([]);
const comparisonNodeIds = ref<string[]>([]);
const trendMetric = ref<TrendMetric>('cpuPercent');
const listTotal = useListTotal();
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({
  collectedFrom: '',
  collectedTo: '',
  environmentId: undefined as string | undefined,
  nodeId: undefined as string | undefined,
});

const latest = computed(
  () =>
    analysisSamples.value.toSorted(
      (left, right) => Date.parse(right.collectedAt) - Date.parse(left.collectedAt),
    )[0],
);
const thresholdResult = computed(() => evaluateDiagnosticThresholds(analysisSamples.value));
const trend = computed(() => buildDiagnosticTrend(analysisSamples.value, trendMetric.value));
const trendPoints = computed(() =>
  trend.value.map((point) => `${point.x.toFixed(2)},${point.y.toFixed(2)}`).join(' '),
);
const trendMinimum = computed(() => Math.min(...trend.value.map((point) => point.value)));
const trendMaximum = computed(() => Math.max(...trend.value.map((point) => point.value)));
const environmentOptions = computed(() =>
  environments.value.map((item) => ({
    label: `${item.name} (${item.code})`,
    value: item.id,
  })),
);
const nodeOptions = computed(() =>
  nodes.value
    .filter((item) => !filters.environmentId || item.environmentId === filters.environmentId)
    .map((item) => ({
      label: `${item.name || item.agentId} (${item.agentId})`,
      value: item.id,
    })),
);
const comparisonNodeOptions = computed(() => {
  const selected = new Set(comparisonNodeIds.value);
  const limitReached = selected.size >= MAX_COMPARISON_NODES;
  return nodeOptions.value.map((option) => ({
    ...option,
    disabled: limitReached && !selected.has(option.value),
  }));
});
const trendMetricOptions = computed(() =>
  (['cpuPercent', 'memoryBytes', 'queueDepth', 'websocketRttMs'] as TrendMetric[]).map((value) => ({
    label: $t(`agent-manager.diagnostics.trendMetrics.${value}`),
    value,
  })),
);
const comparisonRows = computed<ComparisonRow[]>(() =>
  comparisonNodeIds.value
    .filter((nodeId) => Object.hasOwn(comparisonSamples.value, nodeId))
    .map((nodeId) => {
      const node = nodes.value.find((item) => item.id === nodeId);
      const analysis = comparisonSamples.value[nodeId];
      const samples = analysis?.items ?? [];
      const latestSample = samples.toSorted(
        (left, right) => Date.parse(right.collectedAt) - Date.parse(left.collectedAt),
      )[0];
      return {
        environmentName: latestSample?.environmentName || node?.environmentName || '-',
        latest: latestSample,
        nodeId,
        nodeName: node?.name || node?.agentId || latestSample?.agentName || nodeId,
        sampleCount: samples.length,
        status: latestSample ? evaluateDiagnosticThresholds(samples).status : 'unavailable',
        total: analysis?.total ?? 0,
        truncated: analysis?.truncated ?? false,
      };
    }),
);
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'node',
    title: $t('agent-manager.diagnostics.node'),
    width: 240,
  },
  { dataIndex: 'environmentName', title: $t('agent-manager.common.environment'), width: 190 },
  {
    align: 'right' as const,
    dataIndex: 'cpuPercent',
    title: $t('agent-manager.diagnostics.cpu'),
    width: 100,
  },
  {
    dataIndex: 'memoryBytes',
    align: 'right' as const,
    title: $t('agent-manager.diagnostics.memory'),
    width: 120,
  },
  {
    dataIndex: 'heapBytes',
    align: 'right' as const,
    title: $t('agent-manager.diagnostics.heap'),
    width: 120,
  },
  {
    dataIndex: 'diskFreeBytes',
    align: 'right' as const,
    title: $t('agent-manager.diagnostics.diskFree'),
    width: 120,
  },
  {
    align: 'right' as const,
    dataIndex: 'goroutines',
    title: $t('agent-manager.diagnostics.goroutines'),
    width: 110,
  },
  {
    align: 'right' as const,
    dataIndex: 'gcPauseNs',
    title: $t('agent-manager.diagnostics.gcPause'),
    width: 110,
  },
  {
    align: 'right' as const,
    dataIndex: 'openFds',
    title: $t('agent-manager.diagnostics.openFds'),
    width: 100,
  },
  {
    align: 'right' as const,
    dataIndex: 'runningTasks',
    title: $t('agent-manager.diagnostics.running'),
    width: 110,
  },
  {
    align: 'right' as const,
    dataIndex: 'queueDepth',
    title: $t('agent-manager.diagnostics.queue'),
    width: 100,
  },
  {
    dataIndex: 'spoolBytes',
    align: 'right' as const,
    title: $t('agent-manager.diagnostics.spool'),
    width: 120,
  },
  {
    align: 'right' as const,
    dataIndex: 'outboxItems',
    title: $t('agent-manager.diagnostics.outbox'),
    width: 100,
  },
  {
    align: 'right' as const,
    dataIndex: 'deadLetterItems',
    title: $t('agent-manager.diagnostics.deadLetters'),
    width: 120,
  },
  {
    dataIndex: 'reconnectCount',
    align: 'right' as const,
    title: $t('agent-manager.diagnostics.reconnects'),
    width: 110,
  },
  {
    align: 'right' as const,
    dataIndex: 'websocketRttMs',
    title: $t('agent-manager.diagnostics.rtt'),
    width: 110,
  },
  {
    dataIndex: 'unavailableMetrics',
    title: $t('agent-manager.diagnostics.unavailableMetrics'),
    width: 190,
  },
  {
    dataIndex: 'handlerMetrics',
    title: $t('agent-manager.diagnostics.handlerMetrics'),
    width: 130,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'collectedAt',
    title: $t('agent-manager.diagnostics.collectedAt'),
    width: 190,
  },
]);
const comparisonColumns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'nodeName',
    title: $t('agent-manager.diagnostics.node'),
    width: 220,
  },
  { dataIndex: 'environmentName', title: $t('agent-manager.common.environment'), width: 180 },
  {
    dataIndex: 'sampleCount',
    align: 'right' as const,
    title: $t('agent-manager.diagnostics.analysisScope'),
    width: 150,
  },
  {
    align: 'right' as const,
    dataIndex: 'cpuPercent',
    title: $t('agent-manager.diagnostics.cpu'),
    width: 100,
  },
  {
    dataIndex: 'memoryBytes',
    align: 'right' as const,
    title: $t('agent-manager.diagnostics.memory'),
    width: 120,
  },
  {
    align: 'right' as const,
    dataIndex: 'queueDepth',
    title: $t('agent-manager.diagnostics.queue'),
    width: 100,
  },
  {
    align: 'right' as const,
    dataIndex: 'deadLetterItems',
    title: $t('agent-manager.diagnostics.deadLetters'),
    width: 120,
  },
  {
    dataIndex: 'reconnectCount',
    align: 'right' as const,
    title: $t('agent-manager.diagnostics.reconnects'),
    width: 110,
  },
  {
    align: 'right' as const,
    dataIndex: 'websocketRttMs',
    title: $t('agent-manager.diagnostics.rtt'),
    width: 110,
  },
  { dataIndex: 'collectedAt', title: $t('agent-manager.diagnostics.collectedAt'), width: 190 },
  { dataIndex: 'status', title: $t('agent-manager.diagnostics.thresholdStatus'), width: 130 },
]);

function numberValue(value: null | number | string | undefined) {
  const parsed = Number(value ?? 0);
  return Number.isFinite(parsed) ? parsed : 0;
}

function formatBytes(value: null | number | string | undefined) {
  let bytes = numberValue(value);
  if (bytes <= 0) return '0 B';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let unit = 0;
  while (bytes >= 1024 && unit < units.length - 1) {
    bytes /= 1024;
    unit += 1;
  }
  return `${bytes.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`;
}

function formatOptionalBytes(value: null | number | string | undefined) {
  return value === null || value === undefined ? '-' : formatBytes(value);
}

function formatNanoseconds(value: null | number | string | undefined) {
  return `${(numberValue(value) / 1_000_000).toFixed(2)} ms`;
}

function formatTrendValue(value: number) {
  if (trendMetric.value === 'memoryBytes') return formatBytes(value);
  if (trendMetric.value === 'cpuPercent') return `${value.toFixed(1)}%`;
  if (trendMetric.value === 'websocketRttMs') return `${value.toFixed(0)} ms`;
  return value.toFixed(0);
}

function formatHandlerMetrics(value: null | Record<string, unknown> | undefined) {
  return JSON.stringify(value ?? {}, undefined, 2);
}

function toRFC3339(value: string) {
  return value ? new Date(value).toISOString() : undefined;
}

function diagnosticQuery(nodeId?: string) {
  return {
    collectedFrom: toRFC3339(applied.value.collectedFrom),
    collectedTo: toRFC3339(applied.value.collectedTo),
    environmentId: applied.value.environmentId,
    nodeId,
  };
}

function thresholdColor(status: ComparisonRow['status']) {
  return { critical: 'red', healthy: 'green', unavailable: 'default', warning: 'orange' }[status];
}

async function loadOptions() {
  const [environmentData, nodeData] = await Promise.all([
    getRuntimeEnvironmentOptionsApi(),
    getAllAgentNodesApi(),
  ]);
  environments.value = environmentData.items;
  nodes.value = nodeData;
}

async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  errorMessage.value = '';
  try {
    const listParams = {
      ...diagnosticQuery(applied.value.nodeId),
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const tableRequest = getAgentDiagnosticsApi(listParams);
    const analysisRequest = applied.value.nodeId
      ? getAgentDiagnosticAnalysisApi(diagnosticQuery(applied.value.nodeId))
      : Promise.resolve({ items: [], total: 0, truncated: false });
    const [data, analysis] = await Promise.all([tableRequest, analysisRequest]);
    if (!isCurrent()) return;
    items.value = data.items;
    analysisSamples.value = analysis.items;
    analysisTruncated.value = analysis.truncated;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getAgentDiagnosticsApi({ ...listParams, exactTotal: true }, options),
    );
  } catch {
    if (!isCurrent()) return;
    errorMessage.value = $t('agent-manager.common.loadFailed');
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

async function loadComparison() {
  comparisonLoading.value = true;
  comparisonError.value = '';
  try {
    const entries = await Promise.all(
      comparisonNodeIds.value
        .slice(0, MAX_COMPARISON_NODES)
        .map(
          async (nodeId) =>
            [nodeId, await getAgentDiagnosticAnalysisApi(diagnosticQuery(nodeId))] as const,
        ),
    );
    comparisonSamples.value = Object.fromEntries(entries);
  } catch {
    comparisonError.value = $t('agent-manager.diagnostics.comparisonLoadFailed');
  } finally {
    comparisonLoading.value = false;
  }
}

const { applied, refresh, apply, beginRequest } = useListQuery({
  clearSelection: exportSelection.clearSelection,
  filters: () => filters,
  load: loadData,
  pagination,
});

function search() {
  apply();
  comparisonSamples.value = {};
  analysisTruncated.value = false;
  loadData();
}

function reset() {
  filters.collectedFrom = '';
  filters.collectedTo = '';
  filters.environmentId = undefined;
  filters.nodeId = undefined;
  comparisonNodeIds.value = [];
  comparisonSamples.value = {};
  search();
}

function environmentChanged() {
  const available = new Set(nodeOptions.value.map((item) => item.value));
  if (filters.nodeId && !available.has(filters.nodeId)) filters.nodeId = undefined;
  comparisonNodeIds.value = comparisonNodeIds.value.filter((nodeId) => available.has(nodeId));
  comparisonSamples.value = {};
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

onMounted(async () => {
  if (!canViewMetrics.value) return;
  // 等选项时表格就显示加载中，免得先闪出空表和「共 0 条」。
  loading.value = true;
  try {
    await loadOptions();
  } finally {
    loading.value = false;
  }
  await loadData();
});
</script>

<template>
  <BusinessDataView
    :export-selection="exportSelection"
    :description="$t('agent-manager.diagnostics.description')"
    :title="$t('agent-manager.diagnostics.title')"
  >
    <template v-if="activeTab === 'metrics'" #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="$t('agent-manager.common.environment')">
          <a-select
            v-model:value="filters.environmentId"
            :options="environmentOptions"
            allow-clear
            style="width: 230px"
            @change="environmentChanged"
          />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.diagnostics.node')">
          <a-select
            v-model:value="filters.nodeId"
            :options="nodeOptions"
            allow-clear
            show-search
            style="width: 280px"
          />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.diagnostics.from')">
          <a-input v-model:value="filters.collectedFrom" type="datetime-local" />
        </a-form-item>
        <a-form-item :label="$t('agent-manager.diagnostics.to')">
          <a-input v-model:value="filters.collectedTo" type="datetime-local" />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>

    <a-tabs v-model:active-key="activeTab" data-test="agent-diagnostics-tabs">
      <a-tab-pane
        v-if="canViewMetrics"
        key="metrics"
        :tab="$t('agent-manager.diagnostics.metricsTab')"
      >
        <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
        <a-empty
          v-if="!applied.nodeId"
          class="my-6"
          data-test="agent-diagnostics-select-node"
          :description="$t('agent-manager.diagnostics.selectNodeForAnalysis')"
          :image="Empty.PRESENTED_IMAGE_SIMPLE"
        />
        <template v-else-if="latest">
          <a-card class="mb-4" size="small">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div>
                <div class="text-base font-semibold">
                  {{ latest.environmentName }} · {{ latest.agentName || latest.agentId }}
                </div>
                <div class="font-mono text-xs text-muted-foreground">
                  {{ latest.agentId }} · {{ formatDateTime(latest.collectedAt) }}
                </div>
              </div>
              <a-tag :color="thresholdColor(thresholdResult.status)">
                {{ $t(`agent-manager.diagnostics.thresholdStatuses.${thresholdResult.status}`) }}
              </a-tag>
            </div>
          </a-card>
          <a-row class="mb-4" :gutter="[16, 16]">
            <a-col :lg="4" :md="8" :xs="12">
              <a-card size="small">
                <a-statistic
                  :precision="latest.cpuPercent === null ? undefined : 1"
                  :suffix="latest.cpuPercent === null ? undefined : '%'"
                  :title="$t('agent-manager.diagnostics.cpu')"
                  :value="latest.cpuPercent ?? '-'"
                />
              </a-card>
            </a-col>
            <a-col :lg="4" :md="8" :xs="12">
              <a-card size="small">
                <a-statistic
                  :title="$t('agent-manager.diagnostics.memory')"
                  :value="formatOptionalBytes(latest.memoryBytes)"
                />
              </a-card>
            </a-col>
            <a-col :lg="4" :md="8" :xs="12">
              <a-card size="small">
                <a-statistic
                  :title="$t('agent-manager.diagnostics.diskFree')"
                  :value="formatOptionalBytes(latest.diskFreeBytes)"
                />
              </a-card>
            </a-col>
            <a-col :lg="4" :md="8" :xs="12">
              <a-card size="small">
                <a-statistic
                  :title="$t('agent-manager.diagnostics.running')"
                  :value="latest.runningTasks"
                />
              </a-card>
            </a-col>
            <a-col :lg="4" :md="8" :xs="12">
              <a-card size="small">
                <a-statistic
                  :title="$t('agent-manager.diagnostics.queue')"
                  :value="latest.queueDepth"
                />
              </a-card>
            </a-col>
            <a-col :lg="4" :md="8" :xs="12">
              <a-card size="small">
                <a-statistic
                  :title="$t('agent-manager.diagnostics.rtt')"
                  :value="latest.websocketRttMs === null ? '-' : `${latest.websocketRttMs} ms`"
                />
              </a-card>
            </a-col>
          </a-row>

          <a-row class="mb-4" :gutter="[16, 16]">
            <a-col :lg="16" :xs="24">
              <a-card>
                <template #title>
                  <span class="inline-flex items-center gap-1">
                    {{ $t('agent-manager.diagnostics.trendTitle') }}
                    <a-tooltip
                      :title="
                        $t('agent-manager.diagnostics.analysisWindowHint', {
                          count: AGENT_DIAGNOSTIC_ANALYSIS_LIMIT,
                        })
                      "
                    >
                      <IconifyIcon class="size-4 text-muted-foreground" icon="lucide:circle-help" />
                    </a-tooltip>
                    <a-tooltip
                      v-if="analysisTruncated"
                      :title="
                        $t('agent-manager.diagnostics.analysisWindowTruncated', {
                          count: AGENT_DIAGNOSTIC_ANALYSIS_LIMIT,
                        })
                      "
                    >
                      <a-tag class="ms-1" color="blue" data-test="agent-diagnostics-truncated">
                        {{ $t('agent-manager.diagnostics.recentWindow') }}
                      </a-tag>
                    </a-tooltip>
                  </span>
                </template>
                <template #extra>
                  <a-select v-model:value="trendMetric" :options="trendMetricOptions" />
                </template>
                <div v-if="trend.length" class="relative h-56">
                  <div class="absolute left-0 top-0 text-xs text-muted-foreground">
                    {{ formatTrendValue(trendMaximum) }}
                  </div>
                  <svg
                    aria-hidden="true"
                    class="h-full w-full overflow-visible"
                    preserveAspectRatio="none"
                    viewBox="0 0 100 100"
                  >
                    <polyline
                      fill="none"
                      points="0,100 100,100"
                      stroke="currentColor"
                      stroke-opacity="0.15"
                      stroke-width="0.5"
                      vector-effect="non-scaling-stroke"
                    />
                    <polyline
                      class="text-primary"
                      fill="none"
                      :points="trendPoints"
                      stroke="currentColor"
                      stroke-width="2"
                      vector-effect="non-scaling-stroke"
                    />
                  </svg>
                  <div class="absolute bottom-0 left-0 text-xs text-muted-foreground">
                    {{ formatTrendValue(trendMinimum) }}
                  </div>
                </div>
                <a-empty v-else :description="$t('agent-manager.diagnostics.empty')" />
              </a-card>
            </a-col>
            <a-col :lg="8" :xs="24">
              <a-card>
                <template #title>
                  <span class="inline-flex items-center gap-1">
                    {{ $t('agent-manager.diagnostics.thresholdStatus') }}
                    <a-tooltip :title="$t('agent-manager.diagnostics.productDefaultThresholds')">
                      <IconifyIcon class="size-4 text-muted-foreground" icon="lucide:circle-help" />
                    </a-tooltip>
                  </span>
                </template>
                <a-list
                  v-if="thresholdResult.reasons.length"
                  :data-source="thresholdResult.reasons"
                  size="small"
                >
                  <template #renderItem="{ item }">
                    <a-list-item>
                      {{ $t(`agent-manager.diagnostics.thresholdReasons.${item}`) }}
                    </a-list-item>
                  </template>
                </a-list>
                <a-empty v-else :description="$t('agent-manager.diagnostics.noThresholdBreach')" />
              </a-card>
            </a-col>
          </a-row>
        </template>
        <a-empty
          v-else-if="!loading"
          class="my-6"
          :description="$t('agent-manager.diagnostics.noAnalysisSamples')"
          :image="Empty.PRESENTED_IMAGE_SIMPLE"
        />

        <section class="mt-6">
          <h2 class="mb-3 inline-flex items-center gap-1 text-base font-semibold">
            {{ $t('agent-manager.diagnostics.comparisonTitle') }}
            <a-tooltip
              :title="
                $t('agent-manager.diagnostics.comparisonLimitHint', {
                  count: MAX_COMPARISON_NODES,
                  samples: AGENT_DIAGNOSTIC_ANALYSIS_LIMIT,
                })
              "
            >
              <IconifyIcon
                class="size-4 font-normal text-muted-foreground"
                icon="lucide:circle-help"
              />
            </a-tooltip>
          </h2>
          <div class="mb-4 flex flex-wrap gap-3">
            <a-select
              v-model:value="comparisonNodeIds"
              class="min-w-80 flex-1"
              mode="multiple"
              :options="comparisonNodeOptions"
              :placeholder="
                $t('agent-manager.diagnostics.comparisonPlaceholder', {
                  count: MAX_COMPARISON_NODES,
                })
              "
              show-search
            />
            <a-button
              :disabled="!comparisonNodeIds.length"
              :loading="comparisonLoading"
              type="primary"
              @click="loadComparison"
            >
              {{ $t('agent-manager.diagnostics.compare') }}
            </a-button>
          </div>
          <a-alert
            v-if="comparisonError"
            class="mb-4"
            :message="comparisonError"
            show-icon
            type="error"
          />
          <a-table
            :columns="comparisonColumns"
            :data-source="comparisonRows"
            :loading="comparisonLoading"
            :pagination="false"
            :scroll="{ x: 1400 }"
            row-key="nodeId"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'nodeName'">
                <div class="font-medium">{{ record.nodeName }}</div>
                <div class="font-mono text-xs text-muted-foreground">{{ record.nodeId }}</div>
              </template>
              <template v-else-if="column.dataIndex === 'status'">
                <a-tag :color="thresholdColor(record.status)">
                  {{ $t(`agent-manager.diagnostics.thresholdStatuses.${record.status}`) }}
                </a-tag>
              </template>
              <template v-else-if="column.dataIndex === 'sampleCount'">
                <span>
                  {{
                    $t('agent-manager.diagnostics.analysisSampleCount', {
                      count: record.sampleCount,
                      total: record.total,
                    })
                  }}
                </span>
                <a-tag v-if="record.truncated" class="ms-1" color="blue">
                  {{ $t('agent-manager.diagnostics.recentWindow') }}
                </a-tag>
              </template>
              <template v-else-if="column.dataIndex === 'cpuPercent'">
                {{
                  record.latest?.cpuPercent === null || !record.latest
                    ? '-'
                    : `${record.latest.cpuPercent.toFixed(1)}%`
                }}
              </template>
              <template v-else-if="column.dataIndex === 'memoryBytes'">
                {{ record.latest ? formatOptionalBytes(record.latest.memoryBytes) : '-' }}
              </template>
              <template v-else-if="column.dataIndex === 'collectedAt'">
                {{ formatDateTime(record.latest?.collectedAt) || '-' }}
              </template>
              <template v-else>
                {{ record.latest?.[column.dataIndex] ?? '-' }}
              </template>
            </template>
          </a-table>
        </section>

        <section class="mt-6">
          <h2 class="mb-3 text-base font-semibold">
            {{ $t('agent-manager.diagnostics.samplesTitle') }}
          </h2>
          <a-table
            :row-selection="exportSelection.rowSelection"
            :columns="columns"
            :data-source="items"
            :loading="loading"
            :pagination="{
              current: pagination.current,
              pageSize: pagination.pageSize,
              showSizeChanger: true,
              showTotal: listTotal.text,
              total: pagination.total,
            }"
            :scroll="{ x: 2900 }"
            row-key="id"
            @change="tableChange"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'node'">
                <div class="font-medium">{{ record.agentName || record.agentId }}</div>
                <div class="font-mono text-xs text-muted-foreground">{{ record.agentId }}</div>
              </template>
              <template v-else-if="column.dataIndex === 'cpuPercent'">
                {{ record.cpuPercent === null ? '-' : `${record.cpuPercent.toFixed(1)}%` }}
              </template>
              <template
                v-else-if="
                  ['diskFreeBytes', 'heapBytes', 'memoryBytes', 'spoolBytes'].includes(
                    column.dataIndex,
                  )
                "
              >
                {{ formatOptionalBytes(record[column.dataIndex]) }}
              </template>
              <template v-else-if="column.dataIndex === 'gcPauseNs'">
                {{ formatNanoseconds(record.gcPauseNs) }}
              </template>
              <template v-else-if="column.dataIndex === 'websocketRttMs'">
                {{ record.websocketRttMs === null ? '-' : `${record.websocketRttMs} ms` }}
              </template>
              <template v-else-if="column.dataIndex === 'openFds'">
                {{ record.openFds ?? '-' }}
              </template>
              <template v-else-if="column.dataIndex === 'unavailableMetrics'">
                <a-space :size="[4, 4]" wrap>
                  <a-tag
                    v-for="metric in record.unavailableMetrics || []"
                    :key="metric"
                    color="orange"
                  >
                    {{ metric }}
                  </a-tag>
                  <span v-if="!record.unavailableMetrics?.length">-</span>
                </a-space>
              </template>
              <template v-else-if="column.dataIndex === 'handlerMetrics'">
                <a-popover placement="left" trigger="click">
                  <template #content>
                    <pre class="m-0 max-h-80 max-w-xl overflow-auto text-xs" dir="ltr">{{
                      formatHandlerMetrics(record.handlerMetrics)
                    }}</pre>
                  </template>
                  <a-button size="small">
                    {{ $t('agent-manager.diagnostics.viewDetails') }}
                  </a-button>
                </a-popover>
              </template>
            </template>
            <template #emptyText>
              <a-empty :description="$t('agent-manager.diagnostics.empty')" />
            </template>
          </a-table>
        </section>
      </a-tab-pane>
      <a-tab-pane
        v-if="canViewProfiling"
        key="profiling"
        :tab="$t('agent-manager.diagnostics.profilingTab')"
      >
        <ProfilingPanel scope="agent" />
      </a-tab-pane>
    </a-tabs>
  </BusinessDataView>
</template>
