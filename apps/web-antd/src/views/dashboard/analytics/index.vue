<script lang="ts" setup>
import type { AnalysisOverviewItem } from "@vben/common-ui";
import type { EchartsUIType } from "@vben/plugins/echarts";

import { computed, onMounted, ref } from "vue";

import { AnalysisOverview } from "@vben/common-ui";
import {
  SvgBellIcon,
  SvgCakeIcon,
  SvgCardIcon,
  SvgDownloadIcon,
} from "@vben/icons";
import { EchartsUI, useEcharts } from "@vben/plugins/echarts";

import {
  getDashboardStatsApi,
  type DashboardApi,
} from "#/api/system/dashboard";

defineOptions({ name: "DashboardAnalytics" });

const stats = ref<DashboardApi.StatsResult>();
const loginChartRef = ref<EchartsUIType>();
const operChartRef = ref<EchartsUIType>();
const { renderEcharts: renderLoginChart } = useEcharts(loginChartRef);
const { renderEcharts: renderOperChart } = useEcharts(operChartRef);

const overviewItems = computed<AnalysisOverviewItem[]>(() => {
  const o = stats.value?.overview;
  return [
    {
      icon: SvgCardIcon,
      title: "租户数",
      totalTitle: "总租户数",
      totalValue: o?.tenantTotal ?? 0,
      value: o?.tenantTotal ?? 0,
    },
    {
      icon: SvgCakeIcon,
      title: "用户数",
      totalTitle: "总用户数",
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
      title: "今日登录",
      totalTitle: "今日登录数",
      totalValue: o?.todayLoginCount ?? 0,
      value: o?.todayLoginCount ?? 0,
    },
    {
      icon: SvgBellIcon,
      title: "今日操作",
      totalTitle: "今日操作数",
      totalValue: o?.todayOperCount ?? 0,
      value: o?.todayOperCount ?? 0,
    },
  ];
});

function renderTrendChart(
  renderFn: typeof renderLoginChart,
  data: DashboardApi.Trend[],
  color: string,
  title: string,
) {
  renderFn({
    grid: {
      bottom: 0,
      containLabel: true,
      left: "1%",
      right: "1%",
      top: "10%",
    },
    title: { text: title, left: "center", textStyle: { fontSize: 14 } },
    tooltip: { trigger: "axis" },
    xAxis: {
      type: "category",
      boundaryGap: false,
      data: data.map((d) => d.date),
      axisTick: { show: false },
    },
    yAxis: { type: "value", splitNumber: 4 },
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
  renderTrendChart(
    renderLoginChart,
    data.loginTrend,
    "#5ab1ef",
    "近 7 天登录趋势",
  );
  renderTrendChart(
    renderOperChart,
    data.operTrend,
    "#019680",
    "近 7 天操作趋势",
  );
});
</script>

<template>
  <div class="p-5">
    <AnalysisOverview :items="overviewItems" />
    <div class="mt-5 w-full md:flex">
      <div class="md:mr-4 md:w-1/2">
        <div class="rounded-lg bg-white p-4 shadow-sm dark:bg-gray-800">
          <EchartsUI ref="loginChartRef" height="350px" />
        </div>
      </div>
      <div class="mt-5 md:mt-0 md:w-1/2">
        <div class="rounded-lg bg-white p-4 shadow-sm dark:bg-gray-800">
          <EchartsUI ref="operChartRef" height="350px" />
        </div>
      </div>
    </div>
  </div>
</template>
