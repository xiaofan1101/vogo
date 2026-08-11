<script lang="ts" setup>
import { onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type CronApi,
  deleteCronApi,
  getCronListApi,
  runCronApi,
  setCronStatusApi,
} from '#/api/system/cron';

import CronEdit from './edit.vue';

defineOptions({ name: 'CronManagement' });

const loading = ref(false);
const dataSource = ref<CronApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<CronApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: '',
  groupName: '',
  status: undefined as number | undefined,
});

const columns = [
  { dataIndex: 'name', title: '任务名称' },
  { dataIndex: 'groupName', title: '任务分组', width: 120 },
  { dataIndex: 'invokeTarget', title: '调用目标', ellipsis: true },
  { dataIndex: 'cronExpression', title: 'Cron表达式', width: 140 },
  { dataIndex: 'status', title: '状态', width: 100 },
  { dataIndex: 'createdAt', title: '创建时间', width: 180 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 220 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getCronListApi({
      groupName: searchForm.groupName || undefined,
      name: searchForm.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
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

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.name = '';
  searchForm.groupName = '';
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: CronApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: CronApi.Item) {
  Modal.confirm({
    content: `确定要删除任务"${record.name}"吗？`,
    title: '确认删除',
    async onOk() {
      await deleteCronApi([record.id]);
      message.success('操作成功');
      await loadData();
    },
  });
}

async function handleStatusChange(record: CronApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setCronStatusApi(record.id, status);
    record.status = status;
    message.success('操作成功');
  } catch {
    // 恢复原状态
  }
}

function handleRun(record: CronApi.Item) {
  Modal.confirm({
    content: `确定立即执行任务“${record.name}”吗？`,
    title: '立即执行',
    async onOk() {
      await runCronApi(record.id);
      message.success('任务执行完成');
    },
  });
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="任务名称">
          <a-input v-model:value="searchForm.name" allow-clear placeholder="请输入任务名称" />
        </a-form-item>
        <a-form-item label="任务分组">
          <a-input v-model:value="searchForm.groupName" allow-clear placeholder="请输入任务分组" />
        </a-form-item>
        <a-form-item label="状态">
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            placeholder="请选择"
          >
            <a-select-option :value="1">正常</a-select-option>
            <a-select-option :value="2">停用</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">定时任务</span>
        <a-button type="primary" @click="handleAdd">新增任务</a-button>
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
          showTotal: (total: number) => `共 ${total} 条`,
        }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-switch
              :checked="record.status === 1"
              checked-children="正常"
              un-checked-children="停用"
              @change="(checked: boolean) => handleStatusChange(record, checked)"
            />
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleRun(record)">执行</a-button>
            <a-button size="small" type="link" @click="handleEdit(record)"> 编辑 </a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              删除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <CronEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </div>
</template>
