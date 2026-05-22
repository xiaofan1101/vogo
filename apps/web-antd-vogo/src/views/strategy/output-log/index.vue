<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { Modal } from "ant-design-vue";

import { getStrategyOutputLogListApi, type StrategyApi } from "#/api/strategy/strategy";

defineOptions({ name: "StrategyOutputLog" });

const loading = ref(false);
const dataSource = ref<StrategyApi.OutputLogItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({
  outputCode: "",
  outputType: undefined as string | undefined,
  status: undefined as string | undefined,
});

const outputTypes = [
  { label: "HTTP Webhook", value: "http" },
  { label: "Kafka", value: "kafka" },
  { label: "Feishu/Lark", value: "feishu" },
  { label: "Lark", value: "lark" },
  { label: "日志", value: "log" },
];

const columns = [
  { dataIndex: "outputCode", title: "数据输出", width: 160 },
  { dataIndex: "outputType", title: "类型", width: 120 },
  { dataIndex: "eventType", title: "事件模型", width: 180 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "error", ellipsis: true, title: "错误" },
  { dataIndex: "createdAt", title: "输出时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 90 },
];

function formatJsonText(raw: string) {
  try {
    return JSON.stringify(JSON.parse(raw || "{}"), null, 2);
  } catch {
    return raw || "";
  }
}

function previewPayload(record: StrategyApi.OutputLogItem) {
  Modal.info({
    content: () => record.payload,
    title: "输出载荷",
    width: 760,
  });
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getStrategyOutputLogListApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      outputCode: searchForm.outputCode || undefined,
      outputType: searchForm.outputType,
      status: searchForm.status,
    });
    dataSource.value = data.items.map((item) => ({
      ...item,
      payload: formatJsonText(item.payload),
    }));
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
        <a-form-item label="数据输出">
          <a-input v-model:value="searchForm.outputCode" allow-clear placeholder="outputCode" />
        </a-form-item>
        <a-form-item label="类型">
          <a-select
            v-model:value="searchForm.outputType"
            :options="outputTypes"
            allow-clear
            placeholder="全部类型"
            style="width: 160px"
          />
        </a-form-item>
        <a-form-item label="状态">
          <a-select
            v-model:value="searchForm.status"
            allow-clear
            placeholder="全部状态"
            style="width: 130px"
          >
            <a-select-option value="success">success</a-select-option>
            <a-select-option value="failed">failed</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
        </a-form-item>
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
          <template v-if="column.dataIndex === 'outputType'">
            <a-tag color="purple">{{ String(record.outputType).toUpperCase() }}</a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 'failed' ? 'red' : 'green'">{{ record.status }}</a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button size="small" type="link" @click="previewPayload(record)">查看</a-button>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
