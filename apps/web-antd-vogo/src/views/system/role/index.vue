<script lang="ts" setup>
import { onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteRoleApi,
  getRoleListApi,
  type RoleApi,
  type RoleEffectiveStatus,
  setRoleStatusApi,
} from '#/api/system/role';

import RoleEdit from './edit.vue';

defineOptions({ name: 'RoleManagement' });

const loading = ref(false);
const dataSource = ref<RoleApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<RoleApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  effectiveStatus: undefined as RoleEffectiveStatus | undefined,
  name: '',
  status: undefined as number | undefined,
});

const columns = [
  { dataIndex: 'name', title: '角色名称' },
  { dataIndex: 'code', title: '角色编码' },
  { dataIndex: 'dataScope', title: '数据范围', width: 150 },
  { dataIndex: 'status', title: '启用状态', width: 110 },
  { dataIndex: 'effectiveStatus', title: '有效状态', width: 110 },
  { key: 'validity', title: '角色有效期', width: 300 },
  { dataIndex: 'sort', title: '排序', width: 80 },
  { dataIndex: 'createdAt', title: '创建时间', width: 180 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 160 },
];

const effectiveStatusMeta: Record<RoleEffectiveStatus, { color: string; text: string }> = {
  active: { color: 'success', text: '有效中' },
  disabled: { color: 'default', text: '已停用' },
  expired: { color: 'error', text: '已过期' },
  notStarted: { color: 'processing', text: '尚未生效' },
};

function getEffectiveStatusMeta(status?: RoleEffectiveStatus) {
  return status ? effectiveStatusMeta[status] : { color: 'default', text: '未知' };
}

function formatValidity(record: RoleApi.Item) {
  if (!record.validFrom && !record.validUntil) {
    return '永久有效';
  }
  return `${record.validFrom || '不限'} 至 ${record.validUntil || '不限'}`;
}

function dataScopeLabel(scope: number) {
  const labels: Record<number, string> = {
    1: '全部数据',
    2: '本部门',
    3: '本部门及子部门',
    4: '仅本人',
  };
  return labels[scope] || '未知';
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getRoleListApi({
      effectiveStatus: searchForm.effectiveStatus,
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
  searchForm.status = undefined;
  searchForm.effectiveStatus = undefined;
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: RoleApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: RoleApi.Item) {
  Modal.confirm({
    content: `确定要删除角色"${record.name}"吗？`,
    title: '确认删除',
    async onOk() {
      await deleteRoleApi([record.id]);
      message.success('操作成功');
      await loadData();
    },
  });
}

async function handleStatusChange(record: RoleApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setRoleStatusApi(record.id, status);
    message.success('操作成功');
    await loadData();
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
        <a-form-item label="角色名称">
          <a-input v-model:value="searchForm.name" allow-clear placeholder="请输入角色名称" />
        </a-form-item>
        <a-form-item label="启用状态">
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
        <a-form-item label="有效状态">
          <a-select
            v-model:value="searchForm.effectiveStatus"
            :style="{ width: '130px' }"
            allow-clear
            placeholder="请选择"
          >
            <a-select-option value="active">有效中</a-select-option>
            <a-select-option value="notStarted">尚未生效</a-select-option>
            <a-select-option value="expired">已过期</a-select-option>
            <a-select-option value="disabled">已停用</a-select-option>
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
        <span class="text-lg font-medium">角色管理</span>
        <a-button type="primary" @click="handleAdd">新增角色</a-button>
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
              :disabled="record.code === 'superadmin'"
              checked-children="正常"
              un-checked-children="停用"
              @change="(checked: boolean) => handleStatusChange(record, checked)"
            />
          </template>
          <template v-if="column.dataIndex === 'name'">
            <a-space>
              <span>{{ record.name }}</span>
              <a-tag v-if="record.isBuiltin" color="blue">内置角色</a-tag>
            </a-space>
          </template>
          <template v-if="column.dataIndex === 'dataScope'">
            <a-tag>{{ dataScopeLabel(record.dataScope) }}</a-tag>
          </template>
          <template v-if="column.dataIndex === 'effectiveStatus'">
            <a-tag :color="getEffectiveStatusMeta(record.effectiveStatus).color">
              {{ getEffectiveStatusMeta(record.effectiveStatus).text }}
            </a-tag>
          </template>
          <template v-if="column.key === 'validity'">
            <span>{{ formatValidity(record) }}</span>
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleEdit(record)"> 编辑 </a-button>
            <a-button
              v-if="!record.isBuiltin"
              danger
              size="small"
              type="link"
              @click="handleDelete(record)"
            >
              删除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <RoleEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </div>
</template>
