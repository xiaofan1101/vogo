<script lang="ts" setup>
import { ref, h, onMounted } from 'vue';
import { useMessage, useDialog, NButton, NSwitch, NSpace } from 'naive-ui';
import type { DataTableColumns } from 'naive-ui';
import {
  get{{.EntityName}}ListApi,
  delete{{.EntityName}}Api,{{if .HasStatus}}
  set{{.EntityName}}StatusApi,{{end}}
} from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { {{$.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import EditModal from './edit.vue';

defineOptions({ name: '{{.EntityName}}' });

const message = useMessage();
const dialog = useDialog();
const loading = ref(false);
const dataSource = ref<{{$.EntityName}}Api.Item[]>([]);
const total = ref(0);
const queryParams = ref<{{$.EntityName}}Api.ListParams>({ page: 1, pageSize: 10 });
const editModalVisible = ref(false);
const editRecord = ref<{{$.EntityName}}Api.Item | null>(null);

const columns: DataTableColumns<{{$.EntityName}}Api.Item> = [{{range .ListColumns}}{{if eq .Name "status"}}
  {
    title: '{{.Dc}}',
    key: '{{.TsName}}',{{if .Width}}
    width: {{.Width}},{{end}}{{if ne .Align "left"}}
    align: '{{.Align}}',{{end}}
    render(row) {
      return h(NSwitch, {
        value: row.status === 1,
        onUpdateValue: () => handleStatusChange(row.id as number, row.status === 1 ? 2 : 1),
      });
    },
  },{{else}}
  { title: '{{.Dc}}', key: '{{.TsName}}'{{if .Width}}, width: {{.Width}}{{end}}{{if ne .Align "left"}}, align: '{{.Align}}'{{end}} },{{end}}{{end}}
  {
    title: '操作',
    key: 'actions',
    width: 150,
    render(row) {
      return h(NSpace, null, () => [
        h(NButton, { text: true, type: 'primary', size: 'small', onClick: () => handleEdit(row) }, () => '编辑'),
        h(NButton, { text: true, type: 'error', size: 'small', onClick: () => handleDelete([row.id as number]) }, () => '删除'),
      ]);
    },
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
  dialog.warning({
    title: '确认删除？',
    positiveText: '确定',
    negativeText: '取消',
    async onPositiveClick() {
      await delete{{.EntityName}}Api(ids);
      message.success('删除成功');
      loadData();
    },
  });
}
{{if .HasStatus}}
async function handleStatusChange(id: number, status: number) {
  await set{{.EntityName}}StatusApi(id, status);
  message.success('状态变更成功');
  loadData();
}
{{end}}
function handlePageChange(page: number) {
  queryParams.value.page = page;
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
    <n-card class="mb-4">
      <n-form :inline="true" label-placement="left">{{range .QueryColumns}}{{if eq .FormMode "Input"}}
        <n-form-item label="{{.Dc}}">
          <n-input v-model:value="queryParams.{{.TsName}}" clearable placeholder="请输入{{.Dc}}" />
        </n-form-item>{{else if eq .FormMode "InputNumber"}}
        <n-form-item label="{{.Dc}}">
          <n-input-number v-model:value="queryParams.{{.TsName}}" placeholder="请输入{{.Dc}}" />
        </n-form-item>{{else if isSelectFormMode .FormMode}}
        <n-form-item label="{{.Dc}}">
          <n-select v-model:value="queryParams.{{.TsName}}" clearable placeholder="请选择{{.Dc}}" style="width: 150px" />
        </n-form-item>{{else if eq .FormMode "TimeRange"}}
        <n-form-item label="{{.Dc}}">
          <n-date-picker v-model:value="queryParams.{{.TsName}}" type="datetimerange" />
        </n-form-item>{{else if eq .FormMode "DateRange"}}
        <n-form-item label="{{.Dc}}">
          <n-date-picker v-model:value="queryParams.{{.TsName}}" type="daterange" />
        </n-form-item>{{else if eq .FormMode "Date"}}
        <n-form-item label="{{.Dc}}">
          <n-date-picker v-model:value="queryParams.{{.TsName}}" type="date" />
        </n-form-item>{{else if eq .FormMode "Time"}}
        <n-form-item label="{{.Dc}}">
          <n-date-picker v-model:value="queryParams.{{.TsName}}" type="datetime" />
        </n-form-item>{{else}}
        <n-form-item label="{{.Dc}}">
          <n-input v-model:value="queryParams.{{.TsName}}" clearable placeholder="请输入{{.Dc}}" />
        </n-form-item>{{end}}{{end}}
        <n-form-item>
          <n-button type="primary" @click="handleSearch">查询</n-button>
          <n-button class="ml-2" @click="handleReset">重置</n-button>
        </n-form-item>
      </n-form>
    </n-card>
    <n-card>
      <div class="mb-4">
        <n-button type="primary" @click="handleAdd">新增</n-button>
      </div>
      <n-data-table :columns="columns" :data="dataSource" :loading="loading" :row-key="(row: any) => row.id" />
      <n-pagination class="mt-4" :page="queryParams.page" :page-size="queryParams.pageSize" :item-count="total" @update:page="handlePageChange" />
    </n-card>
    <EditModal v-model:visible="editModalVisible" :record="editRecord" @success="handleEditSuccess" />
  </div>
</template>
