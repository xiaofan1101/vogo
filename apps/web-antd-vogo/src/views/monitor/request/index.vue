<script lang="ts" setup>
import type { MonitorOperationsApi } from '#/api/monitor/operations';

import { computed, onMounted, ref } from 'vue';

import {
  getRequestModulesApi,
  getRequestTrendApi,
  getSlowRoutesApi,
} from '#/api/monitor/operations';
import BusinessDataView from '#/components/business-data-view.vue';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'MonitorRequest' });

const loading = ref(false);
const range = ref<MonitorOperationsApi.TimeRange>('24h');
const trend = ref<MonitorOperationsApi.RequestTrendItem[]>([]);
const modules = ref<MonitorOperationsApi.ModuleItem[]>([]);
const slowRoutes = ref<MonitorOperationsApi.SlowRouteItem[]>([]);

const trendColumns = computed(() => [
  {
    customRender: renderDateTimeCell,
    dataIndex: 'at',
    title: $t('operations.common.time'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'requestCount', title: $t('operations.monitor.requestCount'), width: 120 },
  { dataIndex: 'errorCount', title: $t('operations.monitor.errorCount'), width: 120 },
  { dataIndex: 'errorRate', title: $t('operations.monitor.errorRate'), width: 110 },
  { dataIndex: 'averageMs', title: $t('operations.monitor.average'), width: 130 },
  { dataIndex: 'p95Ms', title: $t('operations.monitor.p95'), width: 120 },
]);
const moduleColumns = computed(() => [
  { dataIndex: 'module', title: $t('operations.monitor.module'), width: 220 },
  { dataIndex: 'requestCount', title: $t('operations.monitor.requestCount'), width: 120 },
  { dataIndex: 'errorCount', title: $t('operations.monitor.errorCount'), width: 120 },
  { dataIndex: 'errorRate', title: $t('operations.monitor.errorRate'), width: 110 },
  { dataIndex: 'p95Ms', title: $t('operations.monitor.p95'), width: 120 },
]);
const slowColumns = computed(() => [
  { dataIndex: 'method', title: $t('operations.monitor.method'), width: 90 },
  { dataIndex: 'route', title: $t('operations.monitor.route'), width: 300 },
  { dataIndex: 'requestCount', title: $t('operations.monitor.requestCount'), width: 120 },
  { dataIndex: 'slowCount', title: $t('operations.monitor.slowCount'), width: 110 },
  { dataIndex: 'averageMs', title: $t('operations.monitor.average'), width: 130 },
  { dataIndex: 'maximumMs', title: $t('operations.monitor.maximum'), width: 140 },
  { dataIndex: 'p95Ms', title: $t('operations.monitor.p95'), width: 120 },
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
  <BusinessDataView
    v-access:code="'monitor:request:view'"
    :description="$t('operations.monitor.requestHint')"
    :title="$t('operations.monitor.requestTitle')"
  >
    <template #extra>
      <a-select v-model:value="range" style="width: 110px" @change="loadData">
        <a-select-option value="1h">1h</a-select-option>
        <a-select-option value="24h">24h</a-select-option>
        <a-select-option value="7d">7d</a-select-option>
        <a-select-option value="30d">30d</a-select-option>
      </a-select>
      <a-button :loading="loading" @click="loadData">
        {{ $t('common.refresh') }}
      </a-button>
    </template>
    <section>
      <h2 class="mb-3 text-base font-semibold">{{ $t('operations.monitor.requestTrend') }}</h2>
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="trendColumns"
        :data-source="trend"
        :loading="loading"
        :pagination="false"
        row-key="at"
        size="small"
      />
    </section>
    <section class="mt-6">
      <h2 class="mb-3 text-base font-semibold">{{ $t('operations.monitor.slowRoutes') }}</h2>
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="slowColumns"
        :data-source="slowRoutes"
        :loading="loading"
        :pagination="false"
        row-key="route"
        size="small"
      />
    </section>
    <section class="mt-6">
      <h2 class="mb-3 text-base font-semibold">{{ $t('operations.monitor.moduleRanking') }}</h2>
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="moduleColumns"
        :data-source="modules"
        :loading="loading"
        :pagination="false"
        row-key="module"
        size="small"
      />
    </section>
  </BusinessDataView>
</template>
