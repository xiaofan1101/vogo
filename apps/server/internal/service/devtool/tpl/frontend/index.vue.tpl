<!-- vogo:generated -->
<script lang="ts" setup>
import { ref, onMounted } from 'vue';
import { message, Modal } from 'ant-design-vue';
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
const editRecordId = ref<string | null>(null);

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
  editRecordId.value = null;
  editModalVisible.value = true;
}

// 编辑弹窗按 id 取完整数据，不用列表行：列表行只有进列表的字段。
function handleEdit(id: string) {
  editRecordId.value = id;
  editModalVisible.value = true;
}

function handleDelete(ids: string[]) {
  Modal.confirm({
    title: '确认删除？',
    async onOk() {
      await delete{{.EntityName}}Api(ids);
      message.success('删除成功');
      loadData();
    },
  });
}
{{if .HasStatus}}
async function handleStatusChange(id: string, status: {{.Status.TsType}}) {
  await set{{.EntityName}}StatusApi(id, status);
  message.success('状态变更成功');
  loadData();
}
{{end}}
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
      <a-form layout="inline">{{range .QueryColumns}}{{if eq .FormMode "Input"}}
        <a-form-item label="{{.Dc}}">
          <a-input v-model:value="queryParams.{{.TsName}}" allow-clear placeholder="请输入{{.Dc}}" />
        </a-form-item>{{else if eq .FormMode "InputNumber"}}
        <a-form-item label="{{.Dc}}">
          <a-input-number v-model:value="queryParams.{{.TsName}}" placeholder="请输入{{.Dc}}" />
        </a-form-item>{{else if isSelectFormMode .FormMode}}
        <a-form-item label="{{.Dc}}">
          <a-select v-model:value="queryParams.{{.TsName}}" allow-clear placeholder="请选择{{.Dc}}" style="width: 150px">
          </a-select>
        </a-form-item>{{else if eq .FormMode "TimeRange"}}
        <a-form-item label="{{.Dc}}">
          <a-range-picker v-model:value="queryParams.{{.TsName}}" show-time />
        </a-form-item>{{else if eq .FormMode "DateRange"}}
        <a-form-item label="{{.Dc}}">
          <a-range-picker v-model:value="queryParams.{{.TsName}}" />
        </a-form-item>{{else if eq .FormMode "Date"}}
        <a-form-item label="{{.Dc}}">
          <a-date-picker v-model:value="queryParams.{{.TsName}}" />
        </a-form-item>{{else if eq .FormMode "Time"}}
        <a-form-item label="{{.Dc}}">
          <a-date-picker v-model:value="queryParams.{{.TsName}}" show-time />
        </a-form-item>{{else}}
        <a-form-item label="{{.Dc}}">
          <a-input v-model:value="queryParams.{{.TsName}}" allow-clear placeholder="请输入{{.Dc}}" />
        </a-form-item>{{end}}{{end}}
        <a-form-item>
          <a-button type="primary" @click="handleSearch">查询</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card>
      <div class="mb-4">
        <a-button v-access:code="'{{.ModulePath}}:{{.ShortTable}}:add'" type="primary" @click="handleAdd">新增</a-button>
      </div>
      <a-table :data-source="dataSource" :loading="loading" :pagination="{ current: queryParams.page, pageSize: queryParams.pageSize, total, onChange: handlePageChange }" row-key="id">{{range .ListColumns}}{{if and $.HasStatus (eq .Name "status")}}
        <a-table-column title="{{.Dc}}" data-index="{{.TsName}}"{{if .Width}} :width="{{.Width}}"{{end}}{{if ne .Align "left"}} align="{{.Align}}"{{end}}>
          <template #default="{ record }">
            <a-switch v-access:code="'{{$.ModulePath}}:{{$.ShortTable}}:status'" :checked="record.status === {{$.Status.On}}" @change="handleStatusChange(record.id, record.status === {{$.Status.On}} ? {{$.Status.Off}} : {{$.Status.On}})" />
          </template>
        </a-table-column>{{else}}
        <a-table-column title="{{.Dc}}" data-index="{{.TsName}}"{{if .Width}} :width="{{.Width}}"{{end}}{{if ne .Align "left"}} align="{{.Align}}"{{end}} />{{end}}{{end}}
        <a-table-column title="操作" width="150">
          <template #default="{ record }">
            <a-button v-access:code="'{{.ModulePath}}:{{.ShortTable}}:edit'" type="link" size="small" @click="handleEdit(record.id)">编辑</a-button>
            <a-button v-access:code="'{{.ModulePath}}:{{.ShortTable}}:delete'" type="link" size="small" danger @click="handleDelete([record.id])">删除</a-button>
          </template>
        </a-table-column>
      </a-table>
    </a-card>
    <EditModal v-model:visible="editModalVisible" :record-id="editRecordId" @success="handleEditSuccess" />
  </div>
</template>
