<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';

import {
  getRequestModulesApi,
  getRequestTrendApi,
  getSlowRoutesApi,
  type MonitorOperationsApi,
} from '#/api/monitor/operations';
import { $t } from '#/locales';

defineOptions({ name: 'MonitorRequestAnalysis' });

const loading = ref(false);
const range = ref<MonitorOperationsApi.TimeRange>('24h');
const trend = ref<MonitorOperationsApi.RequestTrendItem[]>([]);
const modules = ref<MonitorOperationsApi.ModuleItem[]>([]);
const slowRoutes = ref<MonitorOperationsApi.SlowRouteItem[]>([]);

const trendColumns = computed(() => [
  { dataIndex: 'at', title: $t('operations.common.time') },
  { dataIndex: 'requestCount', title: $t('operations.monitor.requestCount') },
  { dataIndex: 'errorCount', title: $t('operations.monitor.errorCount') },
  { dataIndex: 'errorRate', title: $t('operations.monitor.errorRate') },
  { dataIndex: 'averageMs', title: $t('operations.monitor.average') },
  { dataIndex: 'p95Ms', title: $t('operations.monitor.p95') },
]);
const moduleColumns = computed(() => [
  { dataIndex: 'module', title: $t('operations.monitor.module') },
  { dataIndex: 'requestCount', title: $t('operations.monitor.requestCount') },
  { dataIndex: 'errorCount', title: $t('operations.monitor.errorCount') },
  { dataIndex: 'errorRate', title: $t('operations.monitor.errorRate') },
  { dataIndex: 'p95Ms', title: $t('operations.monitor.p95') },
]);
const slowColumns = computed(() => [
  { dataIndex: 'method', title: $t('operations.monitor.method'), width: 90 },
  { dataIndex: 'route', title: $t('operations.monitor.route') },
  { dataIndex: 'requestCount', title: $t('operations.monitor.requestCount') },
  { dataIndex: 'slowCount', title: $t('operations.monitor.slowCount') },
  { dataIndex: 'averageMs', title: $t('operations.monitor.average') },
  { dataIndex: 'maximumMs', title: $t('operations.monitor.maximum') },
  { dataIndex: 'p95Ms', title: $t('operations.monitor.p95') },
]);

async function loadData() {
  loading.value = true;
  try {
    const [trendData, moduleData, slowData] = await Promise.all([
      getRequestTrendApi(range.value),
      getRequestModulesApi(range.value),
      getSlowRoutesApi(range.value),
    ]);
    trend.value = trendData.items;
    modules.value = moduleData.items;
    slowRoutes.value = slowData.items;
  } finally {
    loading.value = false;
  }
}

onMounted(loadData);
</script>

<template>
  <div v-access:code="'monitor:request:view'" class="p-4">
    <div class="mb-4 flex items-center justify-between">
      <div>
        <h1 class="text-xl font-semibold">{{ $t('operations.monitor.requestTitle') }}</h1>
        <p class="text-sm text-muted-foreground">{{ $t('operations.monitor.requestHint') }}</p>
      </div>
      <a-space>
        <a-select v-model:value="range" style="width: 110px" @change="loadData">
          <a-select-option value="1h">1h</a-select-option><a-select-option value="24h">24h</a-select-option>
          <a-select-option value="7d">7d</a-select-option><a-select-option value="30d">30d</a-select-option>
        </a-select>
        <a-button :loading="loading" @click="loadData">
          {{ $t('operations.common.refresh') }}
        </a-button>
      </a-space>
    </div>
    <a-space direction="vertical" class="w-full" :size="16">
      <a-card :title="$t('operations.monitor.requestTrend')">
        <a-table
          :columns="trendColumns"
          :data-source="trend"
          :loading="loading"
          :pagination="false"
          row-key="at"
          size="small"
        />
      </a-card>
      <a-card :title="$t('operations.monitor.slowRoutes')">
        <a-table
          :columns="slowColumns"
          :data-source="slowRoutes"
          :loading="loading"
          :pagination="false"
          row-key="route"
          size="small"
        />
      </a-card>
      <a-card :title="$t('operations.monitor.moduleRanking')">
        <a-table
          :columns="moduleColumns"
          :data-source="modules"
          :loading="loading"
          :pagination="false"
          row-key="module"
          size="small"
        />
      </a-card>
    </a-space>
  </div>
</template>
