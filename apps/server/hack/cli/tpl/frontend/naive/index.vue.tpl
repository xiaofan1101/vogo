<script lang="ts" setup>
import { ref, onMounted } from 'vue';
import { message, Modal } from 'ant-design-vue';
import {
  get{{.EntityName}}ListApi,
  delete{{.EntityName}}Api,
  set{{.EntityName}}StatusApi,
} from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { {{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import EditModal from './edit.vue';

defineOptions({ name: '{{.EntityName}}' });

const loading = ref(false);
const dataSource = ref<{{.EntityName}}Api.Item[]>([]);
const total = ref(0);
const queryParams = ref({ page: 1, pageSize: 10, status: undefined as number | undefined });
const editModalVisible = ref(false);
const editRecord = ref<{{.EntityName}}Api.Item | null>(null);

async function loadData() {
  loading.value = true;
  try {
    const res = await get{{.EntityName}}ListApi(queryParams.value);
    dataSource.value = res.items || [];
    total.value = res.total || 0;
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  queryParams.value.page = 1;
  loadData();
}

function handleReset() {
  queryParams.value = { page: 1, pageSize: 10, status: undefined };
  loadData();
}

function handleAdd() {
  editRecord.value = null;
  editModalVisible.value = true;
}

function handleEdit(record: {{.EntityName}}Api.Item) {
  editRecord.value = record;
  editModalVisible.value = true;
}

function handleDelete(ids: number[]) {
  Modal.confirm({
    title: '确认删除？',
    async onOk() {
      await delete{{.EntityName}}Api(ids);
      message.success('删除成功');
      loadData();
    },
  });
}

async function handleStatusChange(id: number, status: number) {
  await set{{.EntityName}}StatusApi(id, status);
  message.success('状态变更成功');
  loadData();
}

function handlePageChange(page: number, pageSize: number) {
  queryParams.value.page = page;
  queryParams.value.pageSize = pageSize;
  loadData();
}

function handleEditSuccess() {
  editModalVisible.value = false;
  loadData();
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="状态">
          <a-select v-model:value="queryParams.status" allow-clear placeholder="请选择" style="width: 120px">
            <a-select-option :value="1">启用</a-select-option>
            <a-select-option :value="2">禁用</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">查询</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card>
      <div class="mb-4">
        <a-button type="primary" @click="handleAdd">新增</a-button>
      </div>
      <a-table :data-source="dataSource" :loading="loading" :pagination="{ current: queryParams.page, pageSize: queryParams.pageSize, total, onChange: handlePageChange }" row-key="id">{{range .BizColumns}}
        <a-table-column title="{{if .Comment}}{{.Comment}}{{else}}{{toPascal .Name}}{{end}}" data-index="{{toCamel .Name}}" />{{end}}
        <a-table-column title="状态" data-index="status">
          <template #default="{ record }">
            <a-switch :checked="record.status === 1" @change="handleStatusChange(record.id, record.status === 1 ? 2 : 1)" />
          </template>
        </a-table-column>
        <a-table-column title="操作" width="150">
          <template #default="{ record }">
            <a-button type="link" size="small" @click="handleEdit(record)">编辑</a-button>
            <a-button type="link" size="small" danger @click="handleDelete([record.id])">删除</a-button>
          </template>
        </a-table-column>
      </a-table>
    </a-card>
    <EditModal v-model:visible="editModalVisible" :record="editRecord" @success="handleEditSuccess" />
  </div>
</template>
