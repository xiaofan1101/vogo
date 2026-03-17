<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import {
  cleanLoginLogApi,
  deleteLoginLogApi,
  getLoginLogListApi,
  type LoginLogApi,
} from "#/api/system/login-log";

import { Modal, message } from "ant-design-vue";

defineOptions({ name: "LoginLogManagement" });

const loading = ref(false);
const dataSource = ref<LoginLogApi.Item[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  username: "",
  ip: "",
  status: undefined as number | undefined,
  dateRange: [] as string[],
});

const columns = [
  { dataIndex: "username", title: "用户名称", width: 140 },
  { dataIndex: "ip", title: "登录IP", width: 140 },
  { dataIndex: "location", title: "登录地点", width: 160 },
  { dataIndex: "browser", title: "浏览器", width: 140 },
  { dataIndex: "os", title: "操作系统", width: 140 },
  { dataIndex: "status", title: "状态", width: 80 },
  { dataIndex: "msg", title: "提示消息", ellipsis: true },
  { dataIndex: "loginTime", title: "登录时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 80 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getLoginLogListApi({
      beginTime: searchForm.dateRange?.[0] || undefined,
      endTime: searchForm.dateRange?.[1] || undefined,
      ip: searchForm.ip || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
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
  searchForm.ip = "";
  searchForm.status = undefined;
  searchForm.dateRange = [];
  pagination.current = 1;
  loadData();
}

function handleDelete(record: LoginLogApi.Item) {
  Modal.confirm({
    content: `确定要删除该登录日志吗？`,
    title: "确认删除",
    async onOk() {
      await deleteLoginLogApi([record.id]);
      message.success("操作成功");
      await loadData();
    },
  });
}

function handleClean() {
  Modal.confirm({
    content: "确定要清空所有登录日志吗？此操作不可恢复！",
    title: "确认清空",
    async onOk() {
      await cleanLoginLogApi();
      message.success("操作成功");
      await loadData();
    },
  });
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="用户名称">
          <a-input v-model:value="searchForm.username" allow-clear placeholder="请输入用户名称" />
        </a-form-item>
        <a-form-item label="登录IP">
          <a-input v-model:value="searchForm.ip" allow-clear placeholder="请输入登录IP" />
        </a-form-item>
        <a-form-item label="状态">
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            placeholder="请选择"
          >
            <a-select-option :value="1">成功</a-select-option>
            <a-select-option :value="0">失败</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="登录时间">
          <a-range-picker v-model:value="searchForm.dateRange" value-format="YYYY-MM-DD" />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">登录日志</span>
        <a-button danger type="primary" @click="handleClean">清空日志</a-button>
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
            <a-tag :color="record.status === 1 ? 'green' : 'red'">
              {{ record.status === 1 ? "成功" : "失败" }}
            </a-tag>
          </template>
          <template v-if="column.key === 'action'">
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              删除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
