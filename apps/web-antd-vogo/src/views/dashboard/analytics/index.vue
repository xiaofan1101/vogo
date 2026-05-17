<script lang="ts" setup>
import type { AnalysisOverviewItem } from "@vben/common-ui";
import type { EchartsUIType } from "@vben/plugins/echarts";
import type { TabOption } from "@vben/types";

import { computed, onMounted, ref } from "vue";

import { AnalysisChartsTabs, AnalysisOverview } from "@vben/common-ui";
import { SvgBellIcon, SvgCakeIcon, SvgCardIcon, SvgDownloadIcon } from "@vben/icons";
import { EchartsUI, useEcharts } from "@vben/plugins/echarts";

import { type DashboardApi, getDashboardStatsApi } from "#/api/system/dashboard";

defineOptions({ name: "DashboardAnalytics" });

const stats = ref<DashboardApi.StatsResult>();
const registerChartRef = ref<EchartsUIType>();
const activeChartRef = ref<EchartsUIType>();
const { renderEcharts: renderRegisterChart } = useEcharts(registerChartRef);
const { renderEcharts: renderActiveChart } = useEcharts(activeChartRef);

const overviewItems = computed<AnalysisOverviewItem[]>(() => {
  const o = stats.value?.overview;
  const items: AnalysisOverviewItem[] = [];
  if (o?.scope === "platform") {
    items.push({
      icon: SvgCardIcon,
      title: "租户",
      totalTitle: "总租户",
      totalValue: o?.tenantTotal ?? 0,
      value: o?.tenantTotal ?? 0,
    });
  }
  items.push(
    {
      icon: SvgCakeIcon,
      title: "用户",
      totalTitle: "总用户",
      totalValue: o?.userTotal ?? 0,
      value: o?.userTotal ?? 0,
    },
    {
      icon: SvgDownloadIcon,
      title: "在线人数",
      totalTitle: "当前在线",
      totalValue: o?.onlineCount ?? 0,
      value: o?.onlineCount ?? 0,
    },
    {
      icon: SvgBellIcon,
      title: "今日活跃",
      totalTitle: "今日活跃量",
      totalValue: o?.todayLoginCount ?? 0,
      value: o?.todayLoginCount ?? 0,
    },
  );
  return items;
});

const chartTabs: TabOption[] = [
  { label: "注册趋势", value: "register" },
  { label: "活跃趋势", value: "active" },
];

function renderTrendChart(
  renderFn: typeof renderRegisterChart,
  data: DashboardApi.Trend[],
  color: string,
) {
  renderFn({
    grid: {
      bottom: 0,
      containLabel: true,
      left: "1%",
      right: "1%",
      top: "2%",
    },
    tooltip: {
      trigger: "axis",
      axisPointer: { lineStyle: { color, width: 1 } },
    },
    xAxis: {
      type: "category",
      boundaryGap: false,
      data: data.map((d) => d.date),
      axisTick: { show: false },
      splitLine: { show: true, lineStyle: { type: "solid", width: 1 } },
    },
    yAxis: {
      type: "value",
      splitNumber: 4,
      axisTick: { show: false },
      splitArea: { show: true },
    },
    series: [
      {
        type: "line",
        smooth: true,
        areaStyle: {},
        data: data.map((d) => d.count),
        itemStyle: { color },
      },
    ],
  });
}

onMounted(async () => {
  const data = await getDashboardStatsApi();
  stats.value = data;
  renderTrendChart(renderRegisterChart, data.registerTrend, "#5ab1ef");
  renderTrendChart(renderActiveChart, data.activeTrend, "#019680");
});
</script>

<template>
  <div class="p-5">
    <AnalysisOverview :items="overviewItems" />
    <AnalysisChartsTabs :tabs="chartTabs" class="mt-5">
      <template #register>
        <EchartsUI ref="registerChartRef" />
      </template>
      <template #active>
        <EchartsUI ref="activeChartRef" />
      </template>
    </AnalysisChartsTabs>
  </div>
</template>
