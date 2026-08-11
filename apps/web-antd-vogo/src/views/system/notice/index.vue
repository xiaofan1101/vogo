<script lang="ts" setup>
import { onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteNoticeApi,
  getNoticeListApi,
  type NoticeApi,
  setNoticeStatusApi,
} from '#/api/system/notice';

import NoticeEdit from './edit.vue';

defineOptions({ name: 'NoticeManagement' });

const loading = ref(false);
const dataSource = ref<NoticeApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<NoticeApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  title: '',
  type: undefined as number | undefined,
  status: undefined as number | undefined,
});

const typeMap: Record<number, { color: string; label: string }> = {
  1: { color: 'blue', label: '通知' },
  2: { color: 'green', label: '公告' },
};

const columns = [
  { dataIndex: 'title', title: '标题' },
  { dataIndex: 'type', title: '类型', width: 100 },
  { dataIndex: 'status', title: '状态', width: 100 },
  { dataIndex: 'sort', title: '排序', width: 80 },
  { dataIndex: 'createdAt', title: '创建时间', width: 180 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 160 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getNoticeListApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
      title: searchForm.title || undefined,
      type: searchForm.type,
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
  searchForm.title = '';
  searchForm.type = undefined;
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: NoticeApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: NoticeApi.Item) {
  Modal.confirm({
    content: `确定要删除"${record.title}"吗？`,
    title: '确认删除',
    async onOk() {
      await deleteNoticeApi([record.id]);
      message.success('操作成功');
      await loadData();
    },
  });
}

async function handleStatusChange(record: NoticeApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setNoticeStatusApi(record.id, status);
    record.status = status;
    message.success('操作成功');
  } catch {
    // 恢复原状态
  }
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
        <a-form-item label="标题">
          <a-input v-model:value="searchForm.title" allow-clear placeholder="请输入标题" />
        </a-form-item>
        <a-form-item label="类型">
          <a-select
            v-model:value="searchForm.type"
            :style="{ width: '120px' }"
            allow-clear
            placeholder="请选择"
          >
            <a-select-option :value="1">通知</a-select-option>
            <a-select-option :value="2">公告</a-select-option>
          </a-select>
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
        <span class="text-lg font-medium">通知公告</span>
        <a-button type="primary" @click="handleAdd">新增公告</a-button>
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
          <template v-if="column.dataIndex === 'type'">
            <a-tag :color="typeMap[record.type]?.color ?? 'default'">
              {{ typeMap[record.type]?.label ?? '未知' }}
            </a-tag>
          </template>
          <template v-if="column.dataIndex === 'status'">
            <a-switch
              :checked="record.status === 1"
              checked-children="正常"
              un-checked-children="停用"
              @change="(checked: boolean) => handleStatusChange(record, checked)"
            />
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleEdit(record)"> 编辑 </a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              删除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <NoticeEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </div>
</template>
