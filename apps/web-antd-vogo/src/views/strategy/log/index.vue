<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { getStrategyLogListApi, type StrategyApi } from "#/api/strategy/strategy";

defineOptions({ name: "StrategyExecutionLog" });

const loading = ref(false);
const dataSource = ref<StrategyApi.LogItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({
  eventType: "",
  matched: undefined as string | undefined,
  ruleId: undefined as string | undefined,
});

const columns = [
  { dataIndex: "eventType", title: "事件模型", width: 160 },
  { dataIndex: "ruleId", title: "策略ID", width: 120 },
  { dataIndex: "decision", title: "决策", width: 100 },
  { dataIndex: "matched", title: "命中", width: 90 },
  { dataIndex: "duration", title: "耗时(ms)", width: 100 },
  { dataIndex: "error", title: "错误", ellipsis: true },
  { dataIndex: "createdAt", title: "执行时间", width: 180 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getStrategyLogListApi({
      eventType: searchForm.eventType || undefined,
      matched: searchForm.matched,
      page: pagination.current,
      pageSize: pagination.pageSize,
      ruleId: searchForm.ruleId,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  pagination.current = 1;
  loadData();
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
    <a-card>
      <a-form class="mb-4" layout="inline">
        <a-form-item label="事件模型">
          <a-input v-model:value="searchForm.eventType" allow-clear />
        </a-form-item>
        <a-form-item label="策略ID">
          <a-input-number v-model:value="searchForm.ruleId" />
        </a-form-item>
        <a-form-item label="命中">
          <a-select v-model:value="searchForm.matched" :style="{ width: '120px' }" allow-clear>
            <a-select-option value="true">是</a-select-option>
            <a-select-option value="false">否</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item><a-button type="primary" @click="handleSearch">搜索</a-button></a-form-item>
      </a-form>
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
          showSizeChanger: true,
        }"
        row-key="id"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'matched'">
            <a-tag :color="record.matched ? 'green' : 'default'">
              {{ record.matched ? "是" : "否" }}
            </a-tag>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
