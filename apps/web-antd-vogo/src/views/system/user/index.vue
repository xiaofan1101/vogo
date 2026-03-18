<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import {
  deleteUserApi,
  getUserListApi,
  resetUserPasswordApi,
  setUserStatusApi,
  type UserApi,
} from "#/api/system/user";

import { Modal, message } from "ant-design-vue";

import UserEdit from "./edit.vue";

defineOptions({ name: "UserManagement" });

const loading = ref(false);
const dataSource = ref<UserApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<UserApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  realName: "",
  status: undefined as number | undefined,
  username: "",
});

const columns = [
  { dataIndex: "username", title: "用户名", width: 120 },
  { dataIndex: "realName", title: "姓名", width: 120 },
  { dataIndex: "deptName", title: "部门", width: 120 },
  { dataIndex: "phone", title: "手机号", width: 140 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 200 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getUserListApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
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
  searchForm.username = "";
  searchForm.realName = "";
  searchForm.status = undefined;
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
    title: "确认删除",
    async onOk() {
      await deleteUserApi([record.id]);
      message.success("操作成功");
      await loadData();
    },
  });
}

async function handleStatusChange(record: UserApi.Item, checked: boolean) {
  const status = checked ? 1 : 0;
  try {
    await setUserStatusApi(record.id, status);
    record.status = status;
    message.success("操作成功");
  } catch {
    // 恢复原状态
  }
}

function handleResetPassword(record: UserApi.Item) {
  Modal.confirm({
    content: `确定要重置用户"${record.username}"的密码为 123456 吗？`,
    title: "重置密码",
    async onOk() {
      await resetUserPasswordApi(record.id, "123456");
      message.success("密码重置成功");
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
        <a-form-item label="用户名">
          <a-input v-model:value="searchForm.username" allow-clear placeholder="请输入用户名" />
        </a-form-item>
        <a-form-item label="姓名">
          <a-input v-model:value="searchForm.realName" allow-clear placeholder="请输入姓名" />
        </a-form-item>
        <a-form-item label="状态">
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            placeholder="请选择"
          >
            <a-select-option :value="1">正常</a-select-option>
            <a-select-option :value="0">停用</a-select-option>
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
        <a-button type="primary" @click="handleAdd">新增用户</a-button>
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
            <a-button size="small" type="link" @click="handleEdit(record)"> 编辑 </a-button>
            <a-button size="small" type="link" @click="handleResetPassword(record)">
              重置密码
            </a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              删除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <UserEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </div>
</template>
