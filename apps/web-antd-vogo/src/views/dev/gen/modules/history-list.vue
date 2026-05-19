<script lang="ts" setup>
import { onMounted, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import { deleteGenCodesApi, type GenApi, getGenCodesListApi, getGenDetailApi } from "#/api/dev/gen";

defineOptions({ name: "HistoryList" });

const emit = defineEmits<{
  select: [detail: GenApi.CodesDetail];
}>();

const loading = ref(false);
const rows = ref<GenApi.CodesItem[]>([]);

const columns = [
  { dataIndex: "tableName", ellipsis: true, title: "数据表", width: "18%" },
  { dataIndex: "tableComment", ellipsis: true, title: "表说明", width: "16%" },
  { dataIndex: "varName", ellipsis: true, title: "实体命名", width: "16%" },
  { dataIndex: "genType", title: "类型", width: "9%" },
  { dataIndex: "genStatus", title: "状态", width: "9%" },
  { dataIndex: "createdAt", ellipsis: true, title: "创建时间", width: "18%" },
  { align: "center" as const, key: "action", title: "操作", width: "14%" },
];

async function loadData() {
  loading.value = true;
  try {
    const result = await getGenCodesListApi({ page: 1, pageSize: 100 });
    rows.value = result.items || [];
  } finally {
    loading.value = false;
  }
}

async function handleContinue(row: GenApi.CodesItem) {
  const detail = await getGenDetailApi(row.id);
  emit("select", detail);
}

function handleDelete(row: GenApi.CodesItem) {
  Modal.confirm({
    content: `确认删除 ${row.tableName} 的生成配置？当前只删除配置记录，不删除已经生成的业务代码和菜单。`,
    onOk: async () => {
      await deleteGenCodesApi([row.id]);
      message.success("删除成功");
      await loadData();
    },
    title: "删除历史记录",
  });
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="history-list">
    <div class="mb-3 flex items-center justify-between">
      <div class="font-medium">历史记录</div>
      <a-button size="small" @click="loadData">刷新</a-button>
    </div>
    <a-table
      class="history-list__table"
      :columns="columns"
      :data-source="rows"
      :loading="loading"
      :pagination="{ pageSize: 6, size: 'small' }"
      row-key="id"
      size="small"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'genStatus'">
          <a-tag :color="record.genStatus === 2 ? 'green' : 'default'">
            {{ record.genStatus === 2 ? "已生成" : "已保存" }}
          </a-tag>
        </template>
        <template v-else-if="column.key === 'action'">
          <a-space>
            <a-button size="small" type="link" @click="handleContinue(record)">继续配置</a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">删除</a-button>
          </a-space>
        </template>
      </template>
    </a-table>
  </div>
</template>

<style scoped>
.history-list__table :deep(.ant-table-cell) {
  padding: 8px;
}

.history-list__table :deep(.ant-btn-link) {
  padding-inline: 2px;
}
</style>
