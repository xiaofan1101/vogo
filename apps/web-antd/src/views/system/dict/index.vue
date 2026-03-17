<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import {
  deleteDictTypeApi,
  type DictTypeApi,
  getDictTypeListApi,
  setDictTypeStatusApi,
} from "#/api/system/dict-type";

import { Modal, message } from "ant-design-vue";

import DictData from "./data.vue";
import DictTypeEdit from "./edit.vue";

defineOptions({ name: "DictManagement" });

const loading = ref(false);
const dataSource = ref<DictTypeApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<DictTypeApi.Item | undefined>();
const dataOpen = ref(false);
const currentDictType = ref("");
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: "",
  type: "",
  status: undefined as number | undefined,
});

const columns = [
  { dataIndex: "name", title: "字典名称" },
  { dataIndex: "type", title: "字典类型" },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "sort", title: "排序", width: 80 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 240 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getDictTypeListApi({
      name: searchForm.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
      type: searchForm.type || undefined,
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
  searchForm.type = "";
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: DictTypeApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: DictTypeApi.Item) {
  Modal.confirm({
    content: `确定要删除字典类型"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteDictTypeApi([record.id]);
      message.success("操作成功");
      await loadData();
    },
  });
}

async function handleStatusChange(record: DictTypeApi.Item, checked: boolean) {
  const status = checked ? 1 : 0;
  try {
    await setDictTypeStatusApi(record.id, status);
    record.status = status;
    message.success("操作成功");
  } catch {
    // 恢复原状态
  }
}

function handleDictData(record: DictTypeApi.Item) {
  currentDictType.value = record.type;
  dataOpen.value = true;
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
        <a-form-item label="字典名称">
          <a-input v-model:value="searchForm.name" allow-clear placeholder="请输入字典名称" />
        </a-form-item>
        <a-form-item label="字典类型">
          <a-input v-model:value="searchForm.type" allow-clear placeholder="请输入字典类型" />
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
        <span class="text-lg font-medium">字典管理</span>
        <a-button type="primary" @click="handleAdd">新增字典类型</a-button>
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
            <a-button size="small" type="link" @click="handleDictData(record)"> 字典数据 </a-button>
            <a-button size="small" type="link" @click="handleEdit(record)"> 编辑 </a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              删除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <DictTypeEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    <DictData v-model:open="dataOpen" :dict-type="currentDictType" />
  </div>
</template>
