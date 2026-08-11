<script lang="ts" setup>
import { onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  clearSystemCronLogApi,
  getSystemCronLogApi,
  getSystemCronLogDetailApi,
  retrySystemCronLogApi,
  type SystemStatusApi,
} from '#/api/system/status';

defineOptions({ name: 'SystemCronLog' });

const loading = ref(false);
const dataSource = ref<SystemStatusApi.CronLogItem[]>([]);
const selectedRowKeys = ref<string[]>([]);
const detailOpen = ref(false);
const detail = ref<SystemStatusApi.CronLogItem>();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ taskName: '', status: undefined as number | undefined });

const columns = [
  { dataIndex: 'taskName', title: '任务名称' },
  { dataIndex: 'invokeTarget', title: '调用目标', width: 180 },
  { dataIndex: 'status', title: '状态', width: 90 },
  { dataIndex: 'error', title: '错误信息', ellipsis: true },
  { dataIndex: 'duration', title: '耗时(ms)', width: 110 },
  { dataIndex: 'startedAt', title: '开始时间', width: 180 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 140 },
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
    selectedRowKeys.value = [];
  } finally {
    loading.value = false;
  }
}

function handleTableChange(page: any) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

async function showDetail(record: SystemStatusApi.CronLogItem) {
  detail.value = (await getSystemCronLogDetailApi(record.id)).item;
  detailOpen.value = true;
}

function retry(record: SystemStatusApi.CronLogItem) {
  Modal.confirm({
    title: '重试任务',
    content: `确定重试“${record.taskName}”吗？`,
    async onOk() {
      await retrySystemCronLogApi(record.id);
      message.success('任务重试完成');
      await loadData();
    },
  });
}

function clearLogs() {
  const ids = selectedRowKeys.value;
  Modal.confirm({
    title: '清理任务日志',
    content:
      ids.length > 0 ? `确定删除选中的 ${ids.length} 条日志吗？` : '确定清空全部任务日志吗？',
    async onOk() {
      await clearSystemCronLogApi(ids);
      message.success('任务日志已清理');
      await loadData();
    },
  });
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
            <a-select-option :value="0">执行中</a-select-option>
            <a-select-option :value="1">成功</a-select-option>
            <a-select-option :value="2">失败</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button
            type="primary"
            @click="
              pagination.current = 1;
              loadData();
            "
          >
            搜索
          </a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">任务日志</span>
        <a-button v-access:code="'system:cron-log:clear'" danger @click="clearLogs">
          {{ selectedRowKeys.length ? `删除选中（${selectedRowKeys.length}）` : '清空日志' }}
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
        :row-selection="{
          selectedRowKeys,
          onChange: (keys: string[]) => (selectedRowKeys = keys),
        }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : record.status === 2 ? 'red' : 'blue'">
              {{ record.status === 1 ? '成功' : record.status === 2 ? '失败' : '执行中' }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button size="small" type="link" @click="showDetail(record)">详情</a-button>
            <a-button
              v-if="record.status === 2"
              v-access:code="'system:cron-log:retry'"
              size="small"
              type="link"
              @click="retry(record)"
            >
              重试
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal v-model:open="detailOpen" :footer="null" title="任务日志详情" width="680px">
      <a-descriptions v-if="detail" :column="1" bordered size="small">
        <a-descriptions-item label="任务名称">{{ detail.taskName }}</a-descriptions-item>
        <a-descriptions-item label="调用目标">{{ detail.invokeTarget }}</a-descriptions-item>
        <a-descriptions-item label="状态">
          {{ detail.status === 1 ? '成功' : detail.status === 2 ? '失败' : '执行中' }}
        </a-descriptions-item>
        <a-descriptions-item label="耗时">{{ detail.duration }} ms</a-descriptions-item>
        <a-descriptions-item label="开始时间">{{ detail.startedAt }}</a-descriptions-item>
        <a-descriptions-item label="结束时间">{{ detail.finishedAt || '-' }}</a-descriptions-item>
        <a-descriptions-item label="重试来源">
          {{ detail.retryOf === '0' ? '-' : detail.retryOf }}
        </a-descriptions-item>
        <a-descriptions-item label="错误信息">
          <pre class="m-0 max-h-64 whitespace-pre-wrap break-all">{{ detail.error || '-' }}</pre>
        </a-descriptions-item>
      </a-descriptions>
    </a-modal>
  </div>
</template>
