<script setup lang="ts">
import type { EchartsUIType, ECOption } from '@vben/plugins/echarts';

import type { TrendPoint } from './data';

import type { MonitorOperationsApi } from '#/api/monitor/operations';

import { computed, nextTick, onMounted, ref, watch } from 'vue';

import { EchartsUI, useEcharts } from '@vben/plugins/echarts';
import { preferences, usePreferences } from '@vben/preferences';
import { convertToRgb } from '@vben/utils';

import { $t } from '#/locales';

import { formatMetric } from './data';

defineOptions({ name: 'MonitorTrendChart' });
const props = defineProps<{
  compact?: boolean;
  points: TrendPoint[];
  range: MonitorOperationsApi.TimeRange;
}>();
const chart = ref<EchartsUIType>();
const { renderEcharts } = useEcharts(chart);
const { isDark, locale } = usePreferences();
const fullTime = (at: number) =>
  new Date(at).toLocaleString(locale.value, {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  });
const options = computed<ECOption>(() => {
  // ECharts color interpolation expects a parsed RGB color, not a CSS Color 4 HSL token.
  const blue = convertToRgb(preferences.theme.colorPrimary);
  const muted = isDark.value ? '#a7b4c8' : '#6c788c';
  const line = isDark.value ? '#303b4c' : '#e9edf3';
  const amber = isDark.value ? '#f2ba64' : '#bf7a20';
  const fontSize = preferences.theme.fontSize;
  const labelSize = fontSize * 0.75;
  const times = props.points.map((point) => String(point.at));
  if (props.compact)
    return {
      animation: false,
      grid: { left: 2, right: 2, top: 2, bottom: 2 },
      xAxis: { type: 'category', data: times, show: false, boundaryGap: false },
      yAxis: { type: 'value', show: false },
      series: [
        {
          type: 'line',
          data: props.points.map((point) => point.requests),
          showSymbol: props.points.filter((point) => point.requests !== null).length < 2,
          symbolSize: 4,
          lineStyle: { color: blue, width: 1.7 },
          itemStyle: { color: blue },
          connectNulls: false,
        },
      ],
    };
  const axis = {
    type: 'category' as const,
    data: times,
    boundaryGap: false,
    axisLine: { show: false },
    axisTick: { show: false },
    axisLabel: {
      color: muted,
      fontSize: labelSize,
      hideOverlap: true,
      interval: Math.max(0, Math.ceil(props.points.length / 6) - 1),
      showMaxLabel: true,
      formatter: (value: string) =>
        new Date(Number(value)).toLocaleString(
          locale.value,
          props.range === '1h' || props.range === '24h'
            ? { hour: '2-digit', minute: '2-digit', hour12: false }
            : { month: '2-digit', day: '2-digit' },
        ),
    },
  };
  return {
    animation: false,
    backgroundColor: 'transparent',
    grid: [
      { left: fontSize * 3.5, right: fontSize * 1.5, top: fontSize * 1.75, height: '44%' },
      { left: fontSize * 3.5, right: fontSize * 1.5, top: '69%', bottom: fontSize * 2 },
    ],
    axisPointer: { link: [{ xAxisIndex: 'all' }], lineStyle: { color: muted, type: 'dashed' } },
    tooltip: {
      trigger: 'axis',
      confine: true,
      renderMode: 'richText',
      backgroundColor: isDark.value ? '#1c2535' : '#ffffff',
      borderColor: line,
      padding: [10, 12],
      textStyle: { color: isDark.value ? '#e7edf6' : '#182230', fontSize: fontSize * 0.875 },
      formatter: (params) => {
        const entry = Array.isArray(params) ? params[0] : params;
        const point = props.points[entry?.dataIndex ?? -1];
        return point
          ? `${fullTime(point.at)}\n${$t('monitor-dashboard.requests')}  ${formatMetric(point.requests)}\nP95  ${formatMetric(point.p95, 1)} ms`
          : '';
      },
    },
    xAxis: [
      { ...axis, axisLabel: { show: false } },
      { ...axis, gridIndex: 1 },
    ],
    yAxis: [
      {
        type: 'value',
        name: $t('monitor-dashboard.requestUnit'),
        minInterval: 1,
        splitNumber: 3,
        nameTextStyle: { color: muted, align: 'right', padding: [0, 6, 0, 0], fontSize: labelSize },
        axisLabel: {
          color: muted,
          fontSize: labelSize,
          formatter: (value: number) =>
            value >= 1000 ? `${formatMetric(value / 1000, 1)}k` : String(value),
        },
        splitLine: { lineStyle: { color: line, type: 'dashed' } },
      },
      {
        type: 'value',
        gridIndex: 1,
        name: 'ms',
        splitNumber: 1,
        nameTextStyle: { color: muted, align: 'right', padding: [0, 6, 0, 0], fontSize: labelSize },
        axisLabel: { color: muted, fontSize: labelSize },
        splitLine: { lineStyle: { color: line, type: 'dashed' } },
      },
    ],
    series: [
      {
        name: $t('monitor-dashboard.requests'),
        type: 'line',
        data: props.points.map((point) => point.requests),
        showSymbol: true,
        symbol: 'circle',
        symbolSize: 4,
        connectNulls: false,
        lineStyle: { color: blue, width: 2 },
        itemStyle: { color: blue },
        areaStyle: { color: blue, opacity: 0.07 },
      },
      {
        name: 'P95',
        type: 'line',
        xAxisIndex: 1,
        yAxisIndex: 1,
        data: props.points.map((point) => point.p95),
        showSymbol: true,
        symbol: 'circle',
        symbolSize: 3,
        connectNulls: false,
        lineStyle: { color: amber, width: 1.8 },
        itemStyle: { color: amber },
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
  <div :aria-hidden="compact || undefined">
    <EchartsUI ref="chart" :height="compact ? '28px' : '17rem'" aria-hidden="true" />
    <table v-if="!compact" class="sr-only">
      <caption>
        {{
          $t('monitor-dashboard.trendTitle')
        }}
      </caption>
      <thead>
        <tr>
          <th>{{ $t('operations.common.time') }}</th>
          <th>{{ $t('monitor-dashboard.requests') }}</th>
          <th>P95 (ms)</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="point in points" :key="point.at">
          <td>{{ fullTime(point.at) }}</td>
          <td>{{ formatMetric(point.requests) }}</td>
          <td>{{ formatMetric(point.p95, 1) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
