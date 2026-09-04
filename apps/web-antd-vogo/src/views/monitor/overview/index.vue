<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';

import {
  getMonitorOverviewApi,
  getRequestModulesApi,
  getRequestTrendApi,
  type MonitorOperationsApi,
} from '#/api/monitor/operations';
import { $t } from '#/locales';

defineOptions({ name: 'MonitorOverview' });

const loading = ref(false);
const range = ref<MonitorOperationsApi.TimeRange>('24h');
const overview = ref<MonitorOperationsApi.Overview>();
const trend = ref<MonitorOperationsApi.RequestTrendItem[]>([]);
const modules = ref<MonitorOperationsApi.ModuleItem[]>([]);

const cards = computed(() => {
  const summary = overview.value?.summary;
  return [
    {
      key: 'requests',
      label: $t('operations.monitor.requestCount'),
      value: summary?.requestCount ?? 0,
    },
    {
      key: 'errors',
      label: $t('operations.monitor.errorRate'),
      value: `${(summary?.errorRate ?? 0).toFixed(2)}%`,
    },
    {
      key: 'p95',
      label: $t('operations.monitor.p95'),
      value: `${(summary?.p95Ms ?? 0).toFixed(1)} ms`,
    },
    { key: 'slow', label: $t('operations.monitor.slowCount'), value: summary?.slowCount ?? 0 },
    {
      key: 'members',
      label: $t('operations.monitor.activeMembers'),
      value: summary?.activeMemberCount ?? 0,
    },
    {
      key: 'admins',
      label: $t('operations.monitor.onlineAdmins'),
      value: summary?.onlineAdminCount ?? 0,
    },
    {
      key: 'tasks',
      label: $t('operations.monitor.pendingTasks'),
      value: summary?.pendingTaskCount ?? 0,
    },
    {
      key: 'services',
      label: $t('operations.monitor.unavailableServices'),
      value: summary?.unavailableServices ?? 0,
    },
    {
      key: 'alerts',
      label: $t('operations.monitor.firingAlerts'),
      value: summary?.firingAlertCount ?? 0,
    },
    {
      key: 'dropped',
      label: $t('operations.monitor.telemetryDropped'),
      value: summary?.telemetryDropped ?? 0,
    },
  ];
});

const trendColumns = computed(() => [
  { dataIndex: 'at', title: $t('operations.common.time'), width: 180 },
  { dataIndex: 'requestCount', title: $t('operations.monitor.requestCount'), width: 120 },
  { dataIndex: 'errorCount', title: $t('operations.monitor.errorCount'), width: 120 },
  { dataIndex: 'errorRate', title: $t('operations.monitor.errorRate'), width: 110 },
  { dataIndex: 'averageMs', title: $t('operations.monitor.average'), width: 120 },
  { dataIndex: 'p95Ms', title: $t('operations.monitor.p95'), width: 120 },
]);

const moduleColumns = computed(() => [
  { dataIndex: 'module', title: $t('operations.monitor.module'), width: 220 },
  { dataIndex: 'requestCount', title: $t('operations.monitor.requestCount'), width: 120 },
  { dataIndex: 'errorRate', title: $t('operations.monitor.errorRate'), width: 110 },
  { dataIndex: 'averageMs', title: $t('operations.monitor.average'), width: 120 },
  { dataIndex: 'p95Ms', title: $t('operations.monitor.p95'), width: 120 },
]);

async function loadData() {
  loading.value = true;
  try {
    const [overviewData, trendData, moduleData] = await Promise.all([
      getMonitorOverviewApi(range.value),
      getRequestTrendApi(range.value),
      getRequestModulesApi(range.value),
    ]);
    overview.value = overviewData;
    trend.value = trendData.items;
    modules.value = moduleData.items;
  } finally {
    loading.value = false;
  }
}

onMounted(loadData);
</script>

<template>
  <div v-access:code="'monitor:overview:view'" class="p-4">
    <div class="mb-4 flex items-center justify-between">
      <div>
        <h1 class="text-xl font-semibold">{{ $t('operations.monitor.overviewTitle') }}</h1>
        <p class="text-sm text-muted-foreground">{{ $t('operations.monitor.overviewHint') }}</p>
      </div>
      <a-space>
        <a-select v-model:value="range" style="width: 110px" @change="loadData">
          <a-select-option value="1h">1h</a-select-option>
          <a-select-option value="24h">24h</a-select-option>
          <a-select-option value="7d">7d</a-select-option>
          <a-select-option value="30d">30d</a-select-option>
        </a-select>
        <a-button :loading="loading" @click="loadData">
          {{ $t('operations.common.refresh') }}
        </a-button>
      </a-space>
    </div>
    <a-spin :spinning="loading">
      <a-row :gutter="[16, 16]">
        <a-col v-for="card in cards" :key="card.key" :xs="12" :md="8" :xl="6">
          <a-card size="small"><a-statistic :title="card.label" :value="card.value" /></a-card>
        </a-col>
        <a-col :span="24">
          <a-card :title="$t('operations.monitor.requestTrend')">
            <a-table
              :scroll="{ x: 'max-content' }"
              :columns="trendColumns"
              :data-source="trend"
              :pagination="false"
              row-key="at"
              size="small"
            >
              <template #bodyCell="{ column, text }">
                <template v-if="column.dataIndex === 'errorRate'">
                  {{ Number(text).toFixed(2) }}%
                </template>
                <template
                  v-else-if="column.dataIndex === 'averageMs' || column.dataIndex === 'p95Ms'"
                >
                  {{ Number(text).toFixed(1) }} ms
                </template>
              </template>
            </a-table>
          </a-card>
        </a-col>
        <a-col :span="24">
          <a-card :title="$t('operations.monitor.moduleRanking')">
            <a-table
              :scroll="{ x: 'max-content' }"
              :columns="moduleColumns"
              :data-source="modules"
              :pagination="false"
              row-key="module"
              size="small"
            >
              <template #bodyCell="{ column, text }">
                <template v-if="column.dataIndex === 'errorRate'">
                  {{ Number(text).toFixed(2) }}%
                </template>
                <template
                  v-else-if="column.dataIndex === 'averageMs' || column.dataIndex === 'p95Ms'"
                >
                  {{ Number(text).toFixed(1) }} ms
                </template>
              </template>
            </a-table>
          </a-card>
        </a-col>
      </a-row>
    </a-spin>
  </div>
</template>
