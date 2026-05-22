<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  getStrategyEventQueueListApi,
  retryStrategyEventQueueApi,
  type StrategyApi,
} from "#/api/strategy/strategy";

defineOptions({ name: "StrategyEventQueue" });

const loading = ref(false);
const retrying = ref(false);
const selectedRowKeys = ref<string[]>([]);
const dataSource = ref<StrategyApi.EventQueueItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({
  eventType: "",
  status: undefined as string | undefined,
});

const columns = [
  { dataIndex: "eventType", title: "事件模型", width: 180 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "retryCount", title: "重试", width: 90 },
  { dataIndex: "error", ellipsis: true, title: "错误" },
  { dataIndex: "scheduledAt", title: "计划时间", width: 180 },
  { dataIndex: "processedAt", title: "处理时间", width: 180 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 130 },
];

function formatJsonText(raw: string) {
  try {
    return JSON.stringify(JSON.parse(raw || "{}"), null, 2);
  } catch {
    return raw || "";
  }
}

function previewPayload(record: StrategyApi.EventQueueItem) {
  Modal.info({
    content: () => record.payload,
    title: "事件载荷",
    width: 760,
  });
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getStrategyEventQueueListApi({
      eventType: searchForm.eventType || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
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

async function retryRows(ids: string[]) {
  if (ids.length === 0) return;
  retrying.value = true;
  try {
    await retryStrategyEventQueueApi(ids);
    message.success("已重新加入待处理队列");
    selectedRowKeys.value = [];
    await loadData();
  } finally {
    retrying.value = false;
  }
}

function handleRetrySelected() {
  retryRows(selectedRowKeys.value);
}

function handleRetryOne(record: StrategyApi.EventQueueItem) {
  retryRows([record.id]);
}

function handleSelectionChange(keys: (number | string)[]) {
  selectedRowKeys.value = keys.map(String);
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
      <div class="mb-4 flex items-center justify-between">
        <a-form layout="inline">
          <a-form-item label="事件模型">
            <a-input v-model:value="searchForm.eventType" allow-clear placeholder="eventType" />
          </a-form-item>
          <a-form-item label="状态">
            <a-select
              v-model:value="searchForm.status"
              allow-clear
              placeholder="全部状态"
              style="width: 130px"
            >
              <a-select-option value="pending">pending</a-select-option>
              <a-select-option value="success">success</a-select-option>
              <a-select-option value="failed">failed</a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item>
            <a-button type="primary" @click="handleSearch">搜索</a-button>
          </a-form-item>
        </a-form>
        <a-button
          :disabled="selectedRowKeys.length === 0"
          :loading="retrying"
          @click="handleRetrySelected"
        >
          重试失败事件
        </a-button>
      </div>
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
        :row-selection="{ selectedRowKeys, onChange: handleSelectionChange }"
        row-key="id"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag
              :color="
                record.status === 'failed' ? 'red' : record.status === 'success' ? 'green' : 'blue'
              "
            >
              {{ record.status }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space>
              <a-button size="small" type="link" @click="previewPayload(record)">查看</a-button>
              <a-button
                v-if="record.status === 'failed'"
                size="small"
                type="link"
                @click="handleRetryOne(record)"
              >
                重试
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
