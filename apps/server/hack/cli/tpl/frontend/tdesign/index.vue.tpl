<script lang="ts" setup>
import { ref, onMounted } from 'vue';
import { MessagePlugin, DialogPlugin } from 'tdesign-vue-next';
import type { PrimaryTableCol } from 'tdesign-vue-next';
import {
  get{{.EntityName}}ListApi,
  delete{{.EntityName}}Api,{{if .HasStatus}}
  set{{.EntityName}}StatusApi,{{end}}
} from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { {{$.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import EditModal from './edit.vue';

defineOptions({ name: '{{.EntityName}}' });

const loading = ref(false);
const dataSource = ref<{{$.EntityName}}Api.Item[]>([]);
const total = ref(0);
const queryParams = ref<{{$.EntityName}}Api.ListParams>({ page: 1, pageSize: 10 });
const editModalVisible = ref(false);
const editRecord = ref<{{$.EntityName}}Api.Item | null>(null);

const columns: PrimaryTableCol[] = [{{range .ListColumns}}
  { title: '{{.Dc}}', colKey: '{{.TsName}}'{{if .Width}}, width: {{.Width}}{{end}}{{if ne .Align "left"}}, align: '{{.Align}}'{{end}} },{{end}}
  {
    title: '操作',
    colKey: 'actions',
    width: 150,
  },
];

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
  queryParams.value = { page: 1, pageSize: 10 };
  loadData();
}

function handleAdd() {
  editRecord.value = null;
  editModalVisible.value = true;
}

function handleEdit(record: {{$.EntityName}}Api.Item) {
  editRecord.value = record;
  editModalVisible.value = true;
}

function handleDelete(ids: number[]) {
  const dlg = DialogPlugin.confirm({
    header: '确认删除？',
    async onConfirm() {
      await delete{{.EntityName}}Api(ids);
      MessagePlugin.success('删除成功');
      dlg.destroy();
      loadData();
    },
  });
}
{{if .HasStatus}}
async function handleStatusChange(id: number, status: number) {
  await set{{.EntityName}}StatusApi(id, status);
  MessagePlugin.success('状态变更成功');
  loadData();
}
{{end}}
function handlePageChange(pageInfo: { current: number; pageSize: number }) {
  queryParams.value.page = pageInfo.current;
  queryParams.value.pageSize = pageInfo.pageSize;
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
    <t-card class="mb-4">
      <t-form layout="inline">{{range .QueryColumns}}{{if eq .FormMode "Input"}}
        <t-form-item label="{{.Dc}}">
          <t-input v-model="queryParams.{{.TsName}}" clearable placeholder="请输入{{.Dc}}" />
        </t-form-item>{{else if eq .FormMode "InputNumber"}}
        <t-form-item label="{{.Dc}}">
          <t-input-number v-model="queryParams.{{.TsName}}" placeholder="请输入{{.Dc}}" />
        </t-form-item>{{else if isSelectFormMode .FormMode}}
        <t-form-item label="{{.Dc}}">
          <t-select v-model="queryParams.{{.TsName}}" clearable placeholder="请选择{{.Dc}}" style="width: 150px" />
        </t-form-item>{{else if eq .FormMode "TimeRange"}}
        <t-form-item label="{{.Dc}}">
          <t-date-range-picker v-model="queryParams.{{.TsName}}" enable-time-picker />
        </t-form-item>{{else if eq .FormMode "DateRange"}}
        <t-form-item label="{{.Dc}}">
          <t-date-range-picker v-model="queryParams.{{.TsName}}" />
        </t-form-item>{{else if eq .FormMode "Date"}}
        <t-form-item label="{{.Dc}}">
          <t-date-picker v-model="queryParams.{{.TsName}}" />
        </t-form-item>{{else if eq .FormMode "Time"}}
        <t-form-item label="{{.Dc}}">
          <t-date-picker v-model="queryParams.{{.TsName}}" enable-time-picker />
        </t-form-item>{{else}}
        <t-form-item label="{{.Dc}}">
          <t-input v-model="queryParams.{{.TsName}}" clearable placeholder="请输入{{.Dc}}" />
        </t-form-item>{{end}}{{end}}
        <t-form-item>
          <t-button theme="primary" @click="handleSearch">查询</t-button>
          <t-button class="ml-2" @click="handleReset">重置</t-button>
        </t-form-item>
      </t-form>
    </t-card>
    <t-card>
      <div class="mb-4">
        <t-button theme="primary" @click="handleAdd">新增</t-button>
      </div>
      <t-table :columns="columns" :data="dataSource" :loading="loading" row-key="id" :pagination="{ current: queryParams.page, pageSize: queryParams.pageSize, total }" @page-change="handlePageChange">
        <template #actions="{ row }">
          <t-link theme="primary" @click="handleEdit(row)">编辑</t-link>
          <t-link theme="danger" class="ml-2" @click="handleDelete([row.id])">删除</t-link>
        </template>{{if .HasStatus}}
        <template #status="{ row }">
          <t-switch :value="row.status === 1" @change="handleStatusChange(row.id, row.status === 1 ? 2 : 1)" />
        </template>{{end}}
      </t-table>
    </t-card>
    <EditModal v-model:visible="editModalVisible" :record="editRecord" @success="handleEditSuccess" />
  </div>
</template>
