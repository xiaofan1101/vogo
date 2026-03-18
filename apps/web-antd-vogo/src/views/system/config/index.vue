<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { type ConfigApi, deleteConfigApi, getConfigListApi } from "#/api/system/config";

import { Modal, message } from "ant-design-vue";

import ConfigEdit from "./edit.vue";

defineOptions({ name: "ConfigManagement" });

const loading = ref(false);
const dataSource = ref<ConfigApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<ConfigApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: "",
  key: "",
  groupName: "",
});

const columns = [
  { dataIndex: "groupName", title: "分组名称", width: 120 },
  { dataIndex: "name", title: "配置名称" },
  { dataIndex: "key", title: "配置键" },
  { dataIndex: "value", title: "配置值", ellipsis: true },
  { dataIndex: "type", title: "类型", width: 100 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "sort", title: "排序", width: 80 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 160 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getConfigListApi({
      groupName: searchForm.groupName || undefined,
      key: searchForm.key || undefined,
      name: searchForm.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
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
  searchForm.name = "";
  searchForm.key = "";
  searchForm.groupName = "";
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: ConfigApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: ConfigApi.Item) {
  Modal.confirm({
    content: `确定要删除配置"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteConfigApi([record.id]);
      message.success("操作成功");
      await loadData();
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
        <a-form-item label="配置名称">
          <a-input v-model:value="searchForm.name" allow-clear placeholder="请输入配置名称" />
        </a-form-item>
        <a-form-item label="配置键">
          <a-input v-model:value="searchForm.key" allow-clear placeholder="请输入配置键" />
        </a-form-item>
        <a-form-item label="分组名称">
          <a-input v-model:value="searchForm.groupName" allow-clear placeholder="请输入分组名称" />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">系统配置</span>
        <a-button type="primary" @click="handleAdd">新增配置</a-button>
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
              {{ record.status === 1 ? "正常" : "停用" }}
            </a-tag>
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

    <ConfigEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </div>
</template>
