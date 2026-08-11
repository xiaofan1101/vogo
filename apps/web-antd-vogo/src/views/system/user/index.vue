<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { IconifyIcon } from '@vben/icons';
import { useUserStore } from '@vben/stores';
import { downloadFileFromBlob } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  type AccountEffectiveStatus,
  deleteUserApi,
  exportUsersApi,
  getUserListApi,
  importUsersApi,
  resetUserPasswordApi,
  setUserStatusApi,
  type UserApi,
} from '#/api/system/user';

import UserEdit from './edit.vue';

defineOptions({ name: 'UserManagement' });

const userStore = useUserStore();
const loading = ref(false);
const dataSource = ref<UserApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<undefined | UserApi.Item>();
const exporting = ref(false);
const importing = ref(false);
const resetOpen = ref(false);
const resetting = ref(false);
const resetPassword = ref('');
const resetTarget = ref<UserApi.Item>();
const currentIsPlatformSuperAdmin = computed(() =>
  Boolean(userStore.userInfo?.roles?.includes('superadmin')),
);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  effectiveStatus: undefined as AccountEffectiveStatus | undefined,
  realName: '',
  status: undefined as number | undefined,
  username: '',
});

const columns = [
  { dataIndex: 'username', title: '用户名', width: 120 },
  { dataIndex: 'realName', title: '姓名', width: 120 },
  { dataIndex: 'deptName', title: '部门', width: 120 },
  { dataIndex: 'phone', title: '手机号', width: 140 },
  { dataIndex: 'status', title: '启用状态', width: 110 },
  { dataIndex: 'effectiveStatus', title: '有效状态', width: 110 },
  { key: 'validity', title: '账号有效期', width: 300 },
  { dataIndex: 'createdAt', title: '创建时间', width: 180 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 200 },
];

const effectiveStatusMeta: Record<AccountEffectiveStatus, { color: string; text: string }> = {
  active: { color: 'success', text: '有效中' },
  disabled: { color: 'default', text: '已停用' },
  expired: { color: 'error', text: '已过期' },
  notStarted: { color: 'processing', text: '尚未生效' },
};

function getEffectiveStatusMeta(status?: AccountEffectiveStatus) {
  return status ? effectiveStatusMeta[status] : { color: 'default', text: '未知' };
}

function formatValidity(record: UserApi.Item) {
  if (!record.validFrom && !record.validUntil) {
    return '永久有效';
  }
  return `${record.validFrom || '不限'} 至 ${record.validUntil || '不限'}`;
}

function isPlatformSuperAdminOperationDisabled(record: UserApi.Item) {
  return (
    record.isLastPlatformSuperAdmin ||
    (record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin.value)
  );
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getUserListApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      effectiveStatus: searchForm.effectiveStatus,
      realName: searchForm.realName || undefined,
      status: searchForm.status,
      username: searchForm.username || undefined,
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
  searchForm.username = '';
  searchForm.realName = '';
  searchForm.status = undefined;
  searchForm.effectiveStatus = undefined;
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: UserApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: UserApi.Item) {
  Modal.confirm({
    content: `确定要删除用户"${record.username}"吗？`,
    title: '确认删除',
    async onOk() {
      await deleteUserApi([record.id]);
      message.success('操作成功');
      await loadData();
    },
  });
}

async function handleStatusChange(record: UserApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setUserStatusApi(record.id, status);
    message.success('操作成功');
    await loadData();
  } catch {
    // 恢复原状态
  }
}

function handleResetPassword(record: UserApi.Item) {
  resetTarget.value = record;
  resetPassword.value = '';
  resetOpen.value = true;
}

async function handleResetPasswordSubmit() {
  if (!resetTarget.value || !resetPassword.value) {
    message.warning('请输入新密码');
    return;
  }
  resetting.value = true;
  try {
    await resetUserPasswordApi(resetTarget.value.id, resetPassword.value);
    message.success('密码重置成功');
    resetOpen.value = false;
  } finally {
    resetting.value = false;
  }
}

async function handleExport() {
  exporting.value = true;
  try {
    const blob = await exportUsersApi({
      effectiveStatus: searchForm.effectiveStatus,
      realName: searchForm.realName || undefined,
      status: searchForm.status,
      username: searchForm.username || undefined,
    });
    downloadFileFromBlob({ fileName: 'users.csv', source: blob });
  } finally {
    exporting.value = false;
  }
}

async function handleImport(file: File) {
  importing.value = true;
  try {
    const result = await importUsersApi(file);
    if (result.failed > 0) {
      Modal.warning({
        content: result.errors.join('\n'),
        title: `导入完成：成功 ${result.imported} 条，失败 ${result.failed} 条`,
      });
    } else {
      message.success(`成功导入 ${result.imported} 条用户`);
    }
    await loadData();
  } finally {
    importing.value = false;
  }
  return false;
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
        <a-form-item label="用户名">
          <a-input v-model:value="searchForm.username" allow-clear placeholder="请输入用户名" />
        </a-form-item>
        <a-form-item label="姓名">
          <a-input v-model:value="searchForm.realName" allow-clear placeholder="请输入姓名" />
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
        <span class="text-lg font-medium">用户管理</span>
        <div class="flex items-center gap-2">
          <a-upload
            accept=".csv,text/csv"
            :before-upload="handleImport"
            :disabled="importing"
            :show-upload-list="false"
          >
            <a-button v-access:code="'system:user:import'" :loading="importing">
              <template #icon><IconifyIcon icon="lucide:upload" /></template>
              导入
            </a-button>
          </a-upload>
          <a-button v-access:code="'system:user:export'" :loading="exporting" @click="handleExport">
            <template #icon><IconifyIcon icon="lucide:download" /></template>
            导出
          </a-button>
          <a-button v-access:code="'system:user:add'" type="primary" @click="handleAdd">
            <template #icon><IconifyIcon icon="lucide:plus" /></template>
            新增用户
          </a-button>
        </div>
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
              v-access:code="'system:user:edit'"
              :checked="record.status === 1"
              :disabled="isPlatformSuperAdminOperationDisabled(record)"
              checked-children="正常"
              un-checked-children="停用"
              @change="(checked: boolean) => handleStatusChange(record, checked)"
            />
          </template>
          <template v-if="column.dataIndex === 'username'">
            <a-space>
              <span>{{ record.username }}</span>
              <a-tag v-if="record.isPlatformSuperAdmin" color="red">平台超管</a-tag>
            </a-space>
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
            <a-button
              v-access:code="'system:user:edit'"
              :disabled="record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin"
              size="small"
              type="link"
              @click="handleEdit(record)"
            >
              编辑
            </a-button>
            <a-button
              v-access:code="'system:user:resetPwd'"
              :disabled="record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin"
              size="small"
              type="link"
              @click="handleResetPassword(record)"
            >
              重置密码
            </a-button>
            <a-button
              v-access:code="'system:user:delete'"
              :disabled="isPlatformSuperAdminOperationDisabled(record)"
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

    <UserEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />

    <a-modal
      v-model:open="resetOpen"
      :confirm-loading="resetting"
      title="重置密码"
      @ok="handleResetPasswordSubmit"
    >
      <a-form layout="vertical">
        <a-form-item :label="`用户：${resetTarget?.username || ''}`">
          <a-input-password
            v-model:value="resetPassword"
            autocomplete="new-password"
            placeholder="请输入符合当前安全策略的新密码"
          />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
