<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import {
  cleanOperLogApi,
  deleteOperLogApi,
  getOperLogListApi,
  type OperLogApi,
} from "#/api/system/oper-log";

import { Modal, message } from "ant-design-vue";

defineOptions({ name: "OperLogManagement" });

const loading = ref(false);
const dataSource = ref<OperLogApi.Item[]>([]);
const detailOpen = ref(false);
const detailRecord = ref<OperLogApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  title: "",
  username: "",
  status: undefined as number | undefined,
  dateRange: [] as string[],
});

const columns = [
  { dataIndex: "title", title: "操作模块", width: 140 },
  { dataIndex: "method", title: "请求方式", width: 100 },
  { dataIndex: "url", title: "请求地址", ellipsis: true },
  { dataIndex: "username", title: "操作人员", width: 120 },
  { dataIndex: "ip", title: "操作IP", width: 140 },
  { dataIndex: "status", title: "状态", width: 80 },
  { dataIndex: "duration", title: "耗时(ms)", width: 100 },
  { dataIndex: "createdAt", title: "操作时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 120 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getOperLogListApi({
      beginTime: searchForm.dateRange?.[0] || undefined,
      endTime: searchForm.dateRange?.[1] || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
      title: searchForm.title || undefined,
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
  searchForm.title = "";
  searchForm.username = "";
  searchForm.status = undefined;
  searchForm.dateRange = [];
  pagination.current = 1;
  loadData();
}

function handleDetail(record: OperLogApi.Item) {
  detailRecord.value = record;
  detailOpen.value = true;
}

function handleDelete(record: OperLogApi.Item) {
  Modal.confirm({
    content: `确定要删除该操作日志吗？`,
    title: "确认删除",
    async onOk() {
      await deleteOperLogApi([record.id]);
      message.success("操作成功");
      await loadData();
    },
  });
}

function handleClean() {
  Modal.confirm({
    content: "确定要清空所有操作日志吗？此操作不可恢复！",
    title: "确认清空",
    async onOk() {
      await cleanOperLogApi();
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
        <a-form-item label="操作模块">
          <a-input v-model:value="searchForm.title" allow-clear placeholder="请输入操作模块" />
        </a-form-item>
        <a-form-item label="操作人员">
          <a-input v-model:value="searchForm.username" allow-clear placeholder="请输入操作人员" />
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
        <a-form-item label="操作时间">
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
        <span class="text-lg font-medium">操作日志</span>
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
            <a-button size="small" type="link" @click="handleDetail(record)"> 详情 </a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              删除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal v-model:open="detailOpen" :footer="null" title="操作日志详情" width="700px">
      <a-descriptions v-if="detailRecord" :column="2" bordered size="small">
        <a-descriptions-item label="操作模块">{{ detailRecord.title }}</a-descriptions-item>
        <a-descriptions-item label="请求方式">{{ detailRecord.method }}</a-descriptions-item>
        <a-descriptions-item label="请求地址" :span="2">
          {{ detailRecord.url }}
        </a-descriptions-item>
        <a-descriptions-item label="操作人员">{{ detailRecord.username }}</a-descriptions-item>
        <a-descriptions-item label="操作IP">{{ detailRecord.ip }}</a-descriptions-item>
        <a-descriptions-item label="操作状态">
          <a-tag :color="detailRecord.status === 1 ? 'green' : 'red'">
            {{ detailRecord.status === 1 ? "成功" : "失败" }}
          </a-tag>
        </a-descriptions-item>
        <a-descriptions-item label="耗时">{{ detailRecord.duration }}ms</a-descriptions-item>
        <a-descriptions-item label="操作时间" :span="2">
          {{ detailRecord.createdAt }}
        </a-descriptions-item>
        <a-descriptions-item label="User-Agent" :span="2">
          {{ detailRecord.userAgent }}
        </a-descriptions-item>
        <a-descriptions-item label="请求参数" :span="2">
          <div style="max-height: 200px; overflow: auto; white-space: pre-wrap">
            {{ detailRecord.requestBody }}
          </div>
        </a-descriptions-item>
        <a-descriptions-item label="响应结果" :span="2">
          <div style="max-height: 200px; overflow: auto; white-space: pre-wrap">
            {{ detailRecord.responseBody }}
          </div>
        </a-descriptions-item>
      </a-descriptions>
    </a-modal>
  </div>
</template>
