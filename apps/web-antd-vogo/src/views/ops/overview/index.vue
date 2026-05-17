<script lang="ts" setup>
import { onMounted, ref } from "vue";

import { getOpsOverviewApi, type OpsApi } from "#/api/ops/ops";

defineOptions({ name: "OpsOverview" });

const loading = ref(false);
const overview = ref<OpsApi.Overview>();

const columns = [
  { dataIndex: "taskName", title: "任务名称" },
  { dataIndex: "invokeTarget", title: "调用目标", width: 180 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "duration", title: "耗时(ms)", width: 110 },
  { dataIndex: "startedAt", title: "开始时间", width: 180 },
];

async function loadData() {
  loading.value = true;
  try {
    overview.value = await getOpsOverviewApi();
  } finally {
    loading.value = false;
  }
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between">
      <span class="text-lg font-medium">运维总览</span>
      <a-button @click="loadData">刷新</a-button>
    </div>
    <a-spin :spinning="loading">
      <a-row :gutter="16" class="mb-4">
        <a-col v-for="item in overview?.statuses ?? []" :key="item.name" :span="8">
          <a-card>
            <a-statistic :title="item.name" :value="item.status" />
            <a-tag :color="item.status === 'ok' ? 'green' : 'red'">{{ item.message }}</a-tag>
          </a-card>
        </a-col>
      </a-row>
      <a-card title="最近任务日志">
        <a-table
          :columns="columns"
          :data-source="overview?.recentCronLog ?? []"
          :pagination="false"
          row-key="id"
          size="middle"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'status'">
              <a-tag :color="record.status === 1 ? 'green' : 'red'">
                {{ record.status === 1 ? "成功" : "失败" }}
              </a-tag>
            </template>
          </template>
        </a-table>
      </a-card>
    </a-spin>
  </div>
</template>
