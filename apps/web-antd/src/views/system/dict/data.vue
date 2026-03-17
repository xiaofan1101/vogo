<script lang="ts" setup>
import { onMounted, reactive, ref, watch } from "vue";

import {
  deleteDictDataApi,
  type DictDataApi,
  getDictDataListApi,
  setDictDataStatusApi,
} from "#/api/system/dict-data";

import { Modal, message } from "ant-design-vue";

import DictDataEdit from "./data-edit.vue";

defineOptions({ name: "DictData" });

const props = defineProps<{
  dictType: string;
}>();

const open = defineModel<boolean>("open", { default: false });

const loading = ref(false);
const dataSource = ref<DictDataApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<DictDataApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  label: "",
  status: undefined as number | undefined,
});

const columns = [
  { dataIndex: "label", title: "数据标签" },
  { dataIndex: "value", title: "数据键值" },
  { dataIndex: "listClass", title: "回显样式", width: 100 },
  { dataIndex: "isDefault", title: "是否默认", width: 100 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "sort", title: "排序", width: 80 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 160 },
];

async function loadData() {
  if (!props.dictType) return;
  loading.value = true;
  try {
    const data = await getDictDataListApi({
      dictType: props.dictType,
      label: searchForm.label || undefined,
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
  searchForm.label = "";
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: DictDataApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: DictDataApi.Item) {
  Modal.confirm({
    content: `确定要删除字典数据"${record.label}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteDictDataApi([record.id]);
      message.success("操作成功");
      await loadData();
    },
  });
}

async function handleStatusChange(record: DictDataApi.Item, checked: boolean) {
  const status = checked ? 1 : 0;
  try {
    await setDictDataStatusApi(record.id, status);
    record.status = status;
    message.success("操作成功");
  } catch {
    // 恢复原状态
  }
}

function handleSuccess() {
  loadData();
}

watch(open, (val) => {
  if (val) {
    pagination.current = 1;
    searchForm.label = "";
    searchForm.status = undefined;
    loadData();
  }
});

onMounted(() => {
  if (open.value) {
    loadData();
  }
});
</script>

<template>
  <a-drawer v-model:open="open" :title="`字典数据 - ${dictType}`" placement="right" size="large">
    <a-form class="mb-4" layout="inline">
      <a-form-item label="数据标签">
        <a-input v-model:value="searchForm.label" allow-clear placeholder="请输入数据标签" />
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

    <div class="mb-4 flex items-center justify-between">
      <span class="text-lg font-medium">字典数据列表</span>
      <a-button type="primary" @click="handleAdd">新增数据</a-button>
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
        <template v-if="column.dataIndex === 'listClass'">
          <a-tag v-if="record.listClass" :color="record.listClass">{{ record.listClass }}</a-tag>
          <span v-else>-</span>
        </template>
        <template v-if="column.dataIndex === 'isDefault'">
          <a-tag :color="record.isDefault === 1 ? 'green' : ''">
            {{ record.isDefault === 1 ? "是" : "否" }}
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
          <a-button danger size="small" type="link" @click="handleDelete(record)"> 删除 </a-button>
        </template>
      </template>
    </a-table>

    <DictDataEdit
      v-model:open="editOpen"
      :dict-type="dictType"
      :record="editRecord"
      @success="handleSuccess"
    />
  </a-drawer>
</template>
