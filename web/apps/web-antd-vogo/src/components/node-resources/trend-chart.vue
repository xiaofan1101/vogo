<script setup lang="ts">
import type { EchartsUIType, ECOption } from '@vben/plugins/echarts';

import type { MonitorOperationsApi } from '#/api/monitor/operations';

import { computed, nextTick, onMounted, ref, watch } from 'vue';

import { EchartsUI, useEcharts } from '@vben/plugins/echarts';
import { preferences, usePreferences } from '@vben/preferences';
import { convertToRgb, formatDate } from '@vben/utils';

/** 节点详情里一项资源的折线图，Agent 节点和 Server 节点共用；没有样本的时间段是断点，不连线。 */
defineOptions({ name: 'NodeTrendChart' });
const props = defineProps<{
  format: (value: number) => string;
  points: { at: string; value: null | number }[];
  range: MonitorOperationsApi.TimeRange;
  title: string;
}>();

const TIME_FORMATS = { '1h': 'HH:mm', '24h': 'HH:mm', '30d': 'MM-DD', '7d': 'MM-DD\nHH:mm' };

const chart = ref<EchartsUIType>();
const { renderEcharts } = useEcharts(chart);
const { isDark } = usePreferences();

const options = computed<ECOption>(() => {
  const primary = convertToRgb(preferences.theme.colorPrimary);
  const muted = isDark.value ? '#a7b4c8' : '#6c788c';
  const gridLine = isDark.value ? '#303b4c' : '#e9edf3';
  const fontSize = preferences.theme.fontSize * 0.75;
  return {
    animation: false,
    backgroundColor: 'transparent',
    grid: { bottom: 6, containLabel: true, left: 8, right: 24, top: 12 },
    series: [
      {
        areaStyle: { color: primary, opacity: 0.08 },
        connectNulls: false,
        data: props.points.map((point) => point.value),
        itemStyle: { color: primary },
        lineStyle: { color: primary, width: 2 },
        showAllSymbol: true,
        symbol: 'circle',
        symbolSize: 3,
        type: 'line',
      },
    ],
    tooltip: {
      backgroundColor: isDark.value ? '#1c2535' : '#ffffff',
      borderColor: gridLine,
      confine: true,
      formatter: (params) => {
        const entry = Array.isArray(params) ? params[0] : params;
        const point = props.points[entry?.dataIndex ?? -1];
        if (!point) return '';
        const value = point.value === null ? '—' : props.format(point.value);
        return `${formatDate(point.at, 'MM-DD HH:mm')}\n${props.title}  ${value}`;
      },
      renderMode: 'richText',
      textStyle: { color: isDark.value ? '#e7edf6' : '#182230', fontSize },
      trigger: 'axis',
    },
    xAxis: {
      axisLabel: {
        color: muted,
        fontSize,
        formatter: (value: string) => formatDate(value, TIME_FORMATS[props.range]),
        hideOverlap: true,
        interval: Math.max(0, Math.ceil(props.points.length / 6) - 1),
      },
      axisLine: { show: false },
      axisTick: { show: false },
      boundaryGap: false,
      data: props.points.map((point) => point.at),
      type: 'category',
    },
    yAxis: {
      axisLabel: { color: muted, fontSize, formatter: (value: number) => props.format(value) },
      min: 0,
      splitLine: { lineStyle: { color: gridLine, type: 'dashed' } },
      splitNumber: 3,
      type: 'value',
    },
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
  <figure class="m-0" role="img" :aria-label="title">
    <figcaption class="text-sm font-medium">{{ title }}</figcaption>
    <EchartsUI ref="chart" height="9rem" aria-hidden="true" />
  </figure>
</template>
