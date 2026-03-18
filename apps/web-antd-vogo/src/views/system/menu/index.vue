<script lang="ts" setup>
import { onMounted, ref } from "vue";

import { deleteMenuApi, getMenuListApi, type MenuApi } from "#/api/system/menu";

import { Modal, message } from "ant-design-vue";

import MenuEdit from "./edit.vue";

defineOptions({ name: "MenuManagement" });

const loading = ref(false);
const dataSource = ref<MenuApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<MenuApi.Item | undefined>();

/** 菜单类型映射 */
const menuTypeMap: Record<number, string> = {
  0: "目录",
  1: "菜单",
  2: "按钮",
};

const columns = [
  { dataIndex: "title", title: "菜单标题", width: 200 },
  { dataIndex: "name", title: "菜单名称", width: 160 },
  { dataIndex: "icon", title: "图标", width: 160 },
  { dataIndex: "type", title: "类型", width: 80 },
  { dataIndex: "path", title: "路由路径", width: 180 },
  { dataIndex: "component", title: "组件路径", width: 200 },
  { dataIndex: "authCode", title: "权限标识", width: 160 },
  { dataIndex: "status", title: "状态", width: 80 },
  { dataIndex: "sort", title: "排序", width: 80 },
  { fixed: "right" as const, key: "action", title: "操作", width: 160 },
];

async function loadData() {
  loading.value = true;
  try {
    dataSource.value = await getMenuListApi();
  } finally {
    loading.value = false;
  }
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: MenuApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: MenuApi.Item) {
  Modal.confirm({
    content: `确定要删除菜单"${record.title}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteMenuApi([record.id]);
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
        <span class="text-lg font-medium">菜单管理</span>
        <a-button type="primary" @click="handleAdd">新增菜单</a-button>
      </div>
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="false"
        :scroll="{ x: 1400 }"
        children-column-name="children"
        default-expand-all-rows
        row-key="id"
        size="middle"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'type'">
            <a-tag :color="record.type === 0 ? 'blue' : record.type === 1 ? 'green' : 'orange'">
              {{ menuTypeMap[record.type as number] }}
            </a-tag>
          </template>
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

    <MenuEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </div>
</template>
