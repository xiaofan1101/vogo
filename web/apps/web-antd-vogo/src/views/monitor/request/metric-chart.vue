<script setup lang="ts">
import type { EchartsUIType, ECOption } from '@vben/plugins/echarts';

import type { TrendPoint } from '../overview/data';

import type { MonitorOperationsApi } from '#/api/monitor/operations';

import { computed, nextTick, onMounted, ref, watch } from 'vue';

import { EchartsUI, useEcharts } from '@vben/plugins/echarts';
import { preferences, usePreferences } from '@vben/preferences';
import { convertToRgb, formatDate } from '@vben/utils';

import { $t } from '#/locales';

import { formatMetric, formatPercent, isMetric } from '../overview/data';

defineOptions({ name: 'RequestMetricChart' });
const props = defineProps<{
  metric: 'errorRate' | 'p95' | 'requests';
  points: TrendPoint[];
  range: MonitorOperationsApi.TimeRange;
}>();
const chart = ref<EchartsUIType>();
const { renderEcharts } = useEcharts(chart);
const { isDark } = usePreferences();
const title = computed(() =>
  $t(`operations.monitor.${props.metric === 'requests' ? 'requestCount' : props.metric}`),
);
const values = computed(() => props.points.map((point) => point[props.metric]));
const peak = computed(() => Math.max(...values.value.filter(isMetric)));
const peakLabel = computed(() =>
  $t('operations.monitor.peakValue', { value: formatValue(peak.value) }),
);

function formatValue(value: null | number) {
  if (!isMetric(value)) return '—';
  if (props.metric === 'errorRate') return formatPercent(value);
  return props.metric === 'p95' ? `${formatMetric(value, 1)} ms` : formatMetric(value);
}

const options = computed<ECOption>(() => {
  const primary = convertToRgb(preferences.theme.colorPrimary);
  const muted = isDark.value ? '#a7b4c8' : '#6c788c';
  const gridLine = isDark.value ? '#303b4c' : '#e9edf3';
  const fontSize = preferences.theme.fontSize * 0.75;
  const data = values.value;
  const peakIndex = data.indexOf(peak.value);
  const peakPosition = data.length > 1 ? peakIndex / (data.length - 1) : 0.5;
  let align: 'center' | 'left' | 'right' = 'center';
  if (peakPosition < 1 / 3) align = 'left';
  if (peakPosition > 2 / 3) align = 'right';
  const axisLabels = { errorRate: '{value}%', p95: '{value} ms', requests: '{value}' };
  const timeFormat = { '1h': 'HH:mm', '24h': 'HH:mm', '7d': 'MM-DD\nHH:mm', '30d': 'MM-DD' };
  return {
    animation: false,
    backgroundColor: 'transparent',
    grid: { left: 8, right: 24, top: 32, bottom: 6, containLabel: true },
    tooltip: {
      trigger: 'axis',
      confine: true,
      renderMode: 'richText',
      backgroundColor: isDark.value ? '#1c2535' : '#ffffff',
      borderColor: gridLine,
      textStyle: { color: isDark.value ? '#e7edf6' : '#182230', fontSize },
      formatter: (params) => {
        const entry = Array.isArray(params) ? params[0] : params;
        const point = props.points[entry?.dataIndex ?? -1];
        return point
          ? `${formatDate(point.at, 'MM-DD HH:mm')}\n${title.value}  ${formatValue(
              point[props.metric],
            )}`
          : '';
      },
    },
    xAxis: {
      type: 'category',
      data: props.points.map((point) => String(point.at)),
      boundaryGap: false,
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: {
        color: muted,
        fontSize,
        hideOverlap: true,
        interval: Math.max(0, Math.ceil(data.length / 6) - 1),
        showMaxLabel: true,
        formatter: (value: string) => formatDate(Number(value), timeFormat[props.range]),
      },
    },
    yAxis: {
      type: 'value',
      minInterval: props.metric === 'requests' ? 1 : undefined,
      splitNumber: 4,
      axisLabel: {
        color: muted,
        fontSize,
        formatter: axisLabels[props.metric],
      },
      splitLine: { lineStyle: { color: gridLine, type: 'dashed' } },
    },
    series: [
      {
        type: 'line',
        data,
        connectNulls: false,
        symbol: 'circle',
        showAllSymbol: true,
        symbolSize: (_, params) => (params.dataIndex === peakIndex ? 7 : 3),
        lineStyle: { color: primary, width: 2 },
        areaStyle: { color: primary, opacity: 0.08 },
        itemStyle: { color: primary },
        label: {
          show: true,
          position: 'top',
          align,
          color: primary,
          fontSize,
          formatter: ({ dataIndex }) => (dataIndex === peakIndex ? peakLabel.value : ''),
        },
      },
    ],
  };
});

async function render() {
  await nextTick();
  await renderEcharts(options.value);
}
watch(options, render);
onMounted(render);
</script>

<template>
  <div role="img" :aria-label="`${title} · ${peakLabel}`">
    <EchartsUI ref="chart" height="12rem" aria-hidden="true" />
  </div>
</template>
