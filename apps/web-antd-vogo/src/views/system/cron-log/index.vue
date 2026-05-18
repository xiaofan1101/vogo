<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { getSystemCronLogApi, type SystemStatusApi } from "#/api/system/status";

defineOptions({ name: "SystemCronLog" });

const loading = ref(false);
const dataSource = ref<SystemStatusApi.CronLogItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ taskName: "", status: undefined as number | undefined });

const columns = [
  { dataIndex: "taskName", title: "任务名称" },
  { dataIndex: "invokeTarget", title: "调用目标", width: 180 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "error", title: "错误信息", ellipsis: true },
  { dataIndex: "duration", title: "耗时(ms)", width: 110 },
  { dataIndex: "startedAt", title: "开始时间", width: 180 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getSystemCronLogApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
      taskName: searchForm.taskName || undefined,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="任务名称">
          <a-input v-model:value="searchForm.taskName" allow-clear />
        </a-form-item>
        <a-form-item label="状态">
          <a-select v-model:value="searchForm.status" allow-clear style="width: 120px">
            <a-select-option :value="1">成功</a-select-option>
            <a-select-option :value="2">失败</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="loadData">搜索</a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card title="任务日志">
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
        }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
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
  </div>
</template>
