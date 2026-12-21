<script lang="ts" setup>
import type { MonitorOperationsApi } from '#/api/monitor/operations';

import { computed, h, ref, shallowRef, watch } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';

import { useElementSize } from '@vueuse/core';

import {
  getRequestModulesApi,
  getRequestTrendApi,
  getSlowRoutesApi,
} from '#/api/monitor/operations';
import BusinessDataView from '#/components/business-data-view.vue';
import { $t, $te } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { withNote } from '#/utils/list-text';

import {
  buildTrendPoints,
  formatMetric,
  formatPercent,
  isMetric,
  rangeIntervals,
} from '../overview/data';
import PanelMessage from '../overview/panel-message.vue';
import MetricChart from './metric-chart.vue';

defineOptions({ name: 'MonitorRequest' });

const { hasAccessByCodes } = useAccess();
const canView = computed(() => hasAccessByCodes(['monitor:request:view']));
const range = ref<MonitorOperationsApi.TimeRange>('24h');
const refreshIndex = ref(0);
const metric = ref<'errorRate' | 'p95' | 'requests'>('requests');
const activeTab = ref('slow');
const detailsOpen = ref(false);
const trendSection = ref<HTMLElement>();
const { width } = useElementSize(trendSection);
const narrow = computed(() => width.value > 0 && width.value < 560);
const countWidth = computed(() => (narrow.value ? 88 : 120));
const metrics = computed(() => [
  { label: $t('operations.monitor.requestCount'), value: 'requests' },
  { label: $t('operations.monitor.p95'), value: 'p95' },
  { label: $t('operations.monitor.errorRate'), value: 'errorRate' },
]);

function useRows<T>(request: (range: MonitorOperationsApi.TimeRange) => Promise<{ items: T[] }>) {
  const rows = shallowRef<{ failed: boolean; items: T[]; loading: boolean }>({
    failed: false,
    items: [],
    loading: false,
  });
  watch(
    [range, refreshIndex, canView],
    async ([selected, , allowed], _, onCleanup) => {
      rows.value = { failed: false, items: [], loading: allowed };
      if (!allowed) return;
      // 切换时段或离开页面后，旧请求的结果不再属于当前视图。
      let current = true;
      onCleanup(() => {
        current = false;
      });
      try {
        const { items } = await request(selected);
        if (current) rows.value = { failed: false, items: items ?? [], loading: false };
      } catch {
        if (current) rows.value = { failed: true, items: [], loading: false };
      }
    },
    { immediate: true },
  );
  return rows;
}

const trend = useRows(getRequestTrendApi);
const modules = useRows(getRequestModulesApi);
const slowRoutes = useRows(getSlowRoutesApi);
const loading = computed(
  () => trend.value.loading || modules.value.loading || slowRoutes.value.loading,
);
const points = computed(() => buildTrendPoints(trend.value.items, range.value));
const hasSamples = computed(() => points.value.some((point) => isMetric(point[metric.value])));
const slowRouteKey = (row: MonitorOperationsApi.SlowRouteItem) => `${row.method} ${row.route}`;

function countColumn(dataIndex: 'errorCount' | 'requestCount' | 'slowCount', max?: number) {
  const showBar = !narrow.value && isMetric(max) && max > 0;
  return {
    dataIndex,
    title: $t(`operations.monitor.${dataIndex}`),
    align: 'right' as const,
    width: showBar ? 156 : countWidth.value,
    customRender: ({ text }: { text: number }) => {
      const count = formatMetric(text);
      if (!showBar || !isMetric(text)) return count;
      return h('span', { class: 'inline-flex items-center gap-2 tabular-nums' }, [
        h(
          'span',
          { class: 'h-1.5 w-12 overflow-hidden rounded-full bg-primary/10', 'aria-hidden': true },
          [
            h('span', {
              class: 'block h-full rounded-full bg-primary/70',
              style: { width: `${(100 * text) / max}%` },
            }),
          ],
        ),
        h('span', { class: 'min-w-12' }, count),
      ]);
    },
  };
}

function durationColumn(name: 'average' | 'maximum' | 'p95') {
  return {
    dataIndex: `${name}Ms`,
    title: $t(`operations.monitor.${name}`),
    align: 'right' as const,
    width: 130,
    customRender: ({ text, record }: { text: number; record: { requestCount: number } }) =>
      record.requestCount > 0 && isMetric(text) ? `${formatMetric(text, 1)} ms` : '—',
  };
}

const errorRateColumn = computed(() => ({
  dataIndex: 'errorRate',
  title: $t('operations.monitor.errorRate'),
  align: 'right' as const,
  width: 110,
  customRender: ({ text, record }: { text: number; record: { requestCount: number } }) =>
    record.requestCount > 0 ? formatPercent(text) : '—',
}));
const trendColumns = computed(() => [
  {
    customRender: renderDateTimeCell,
    dataIndex: 'at',
    title: $t('operations.common.time'),
    width: LIST_WIDTH.dateTime,
  },
  countColumn('requestCount'),
  countColumn('errorCount'),
  errorRateColumn.value,
  durationColumn('average'),
  durationColumn('p95'),
]);
const moduleColumns = computed(() => [
  {
    dataIndex: 'module',
    title: $t('operations.monitor.module'),
    width: 156,
    customRender: ({ text }: { text: string }) => {
      const key = `monitor-dashboard.moduleNames.${text}`;
      return $te(key) ? withNote($t(key), text) : text;
    },
  },
  countColumn('requestCount', modules.value.items[0]?.requestCount),
  countColumn('errorCount'),
  errorRateColumn.value,
  durationColumn('p95'),
]);
const slowColumns = computed(() => [
  { dataIndex: 'method', title: $t('operations.monitor.method'), width: 80 },
  // 小屏换行显示路由，给慢请求数留出空间。
  narrow.value
    ? { dataIndex: 'route', title: $t('operations.monitor.route'), width: 128, ellipsis: false }
    : { dataIndex: 'route', title: $t('operations.monitor.route'), width: 300 },
  countColumn('slowCount', slowRoutes.value.items[0]?.slowCount),
  countColumn('requestCount'),
  durationColumn('average'),
  durationColumn('maximum'),
  durationColumn('p95'),
]);
</script>

<template>
  <BusinessDataView v-if="canView" :title="$t('operations.monitor.requestTitle')">
    <template #extra>
      <a-select
        v-model:value="range"
        :aria-label="$t('monitor-dashboard.rangeLabel')"
        style="min-width: 128px"
      >
        <a-select-option v-for="key in Object.keys(rangeIntervals)" :key="key" :value="key">
          {{ $t(`monitor-dashboard.range${key}`) }}
        </a-select-option>
      </a-select>
      <a-button :loading="loading" @click="refreshIndex++">
        <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
        {{ $t('common.refresh') }}
      </a-button>
    </template>

    <section ref="trendSection" class="min-w-0" :aria-label="$t('operations.monitor.requestTrend')">
      <div class="mb-1 flex flex-wrap items-center justify-between gap-2">
        <a-segmented v-model:value="metric" :options="metrics" class="max-w-full overflow-x-auto" />
        <a-button
          type="link"
          size="small"
          :disabled="!trend.items.length"
          @click="detailsOpen = true"
        >
          {{ $t('operations.monitor.trendDetails') }}
          <IconifyIcon v-if="!narrow" icon="lucide:table-2" class="ms-1" />
        </a-button>
      </div>
      <MetricChart v-if="hasSamples" :points="points" :metric="metric" :range="range" />
      <PanelMessage
        v-else
        :loading="trend.loading"
        :failed="trend.failed"
        @retry="refreshIndex++"
      />
    </section>

    <a-tabs v-model:active-key="activeTab" destroy-inactive-tab-pane>
      <a-tab-pane key="slow" :tab="$t('operations.monitor.slowRoutes')">
        <PanelMessage v-if="slowRoutes.failed" failed @retry="refreshIndex++" />
        <a-table
          v-else
          main-table
          :scroll="{ x: 'max-content' }"
          :columns="slowColumns"
          :data-source="slowRoutes.items"
          :loading="slowRoutes.loading"
          :pagination="false"
          :row-key="slowRouteKey"
          size="small"
        >
          <template #bodyCell="{ column, text }">
            <a-tag
              v-if="column.dataIndex === 'method'"
              :color="text === 'GET' ? 'green' : 'blue'"
              >{{ text }}</a-tag
            >
            <span
              v-else-if="column.dataIndex === 'route'"
              class="font-mono text-xs [overflow-wrap:anywhere]"
              dir="ltr"
            >
              <template v-if="narrow">
                <template v-for="(part, i) in text?.split('/')" :key="i">
                  <template v-if="i"><wbr />/</template>{{ part }}
                </template>
              </template>
              <template v-else>{{ text }}</template>
            </span>
          </template>
        </a-table>
      </a-tab-pane>
      <a-tab-pane key="modules" :tab="$t('operations.monitor.moduleRanking')">
        <PanelMessage v-if="modules.failed" failed @retry="refreshIndex++" />
        <a-table
          v-else
          main-table
          :scroll="{ x: 'max-content' }"
          :columns="moduleColumns"
          :data-source="modules.items"
          :loading="modules.loading"
          :pagination="false"
          row-key="module"
          size="small"
        />
      </a-tab-pane>
    </a-tabs>

    <a-drawer
      v-model:open="detailsOpen"
      :title="$t('operations.monitor.trendDetails')"
      width="min(940px, 100vw)"
      :push="false"
      destroy-on-close
    >
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="trendColumns"
        :data-source="trend.items"
        :loading="trend.loading"
        :pagination="false"
        row-key="at"
        size="small"
      />
    </a-drawer>
  </BusinessDataView>
</template>
