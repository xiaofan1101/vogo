<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { getMemberLoginLogApi, type MemberApi } from "#/api/member/member";

defineOptions({ name: "TenantMemberLoginLog" });

const loading = ref(false);
const dataSource = ref<MemberApi.LoginLogItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ keyword: "", success: undefined as string | undefined });

const columns = [
  { dataIndex: "username", title: "账号", width: 160 },
  { dataIndex: "ip", title: "IP", width: 140 },
  { dataIndex: "userAgent", title: "User Agent", ellipsis: true },
  { dataIndex: "success", title: "结果", width: 100 },
  { dataIndex: "message", title: "消息", width: 180 },
  { dataIndex: "createdAt", title: "登录时间", width: 180 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getMemberLoginLogApi({
      keyword: searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      success: searchForm.success,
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
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="账号">
          <a-input v-model:value="searchForm.keyword" allow-clear placeholder="请输入账号" />
        </a-form-item>
        <a-form-item label="结果">
          <a-select v-model:value="searchForm.success" allow-clear style="width: 120px">
            <a-select-option value="true">成功</a-select-option>
            <a-select-option value="false">失败</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card title="会员登录日志">
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
        }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'success'">
            <a-tag :color="record.success ? 'green' : 'red'">
              {{ record.success ? "成功" : "失败" }}
            </a-tag>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
