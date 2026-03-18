<script lang="ts" setup>
import { onMounted, ref } from "vue";

import { deleteDeptApi, type DeptApi, getDeptListApi } from "#/api/system/dept";

import { Modal, message } from "ant-design-vue";

import DeptEdit from "./edit.vue";

defineOptions({ name: "DeptManagement" });

const loading = ref(false);
const dataSource = ref<DeptApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<DeptApi.Item | undefined>();

const columns = [
  { dataIndex: "name", title: "部门名称" },
  { dataIndex: "leader", title: "负责人", width: 120 },
  { dataIndex: "phone", title: "联系电话", width: 140 },
  { dataIndex: "email", title: "邮箱", width: 180 },
  {
    dataIndex: "status",
    title: "状态",
    width: 80,
  },
  { dataIndex: "sort", title: "排序", width: 80 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 160 },
];

async function loadData() {
  loading.value = true;
  try {
    dataSource.value = await getDeptListApi();
  } finally {
    loading.value = false;
  }
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: DeptApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: DeptApi.Item) {
  Modal.confirm({
    content: `确定要删除部门"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteDeptApi([record.id]);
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
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">部门管理</span>
        <a-button type="primary" @click="handleAdd">新增部门</a-button>
      </div>
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="false"
        children-column-name="children"
        default-expand-all-rows
        row-key="id"
        size="middle"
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

    <DeptEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </div>
</template>
