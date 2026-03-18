<script lang="ts" setup>
import { ref, onMounted } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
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
  ElMessageBox.confirm('确认删除？', '提示', { type: 'warning' }).then(async () => {
    await delete{{.EntityName}}Api(ids);
    ElMessage.success('删除成功');
    loadData();
  });
}
{{if .HasStatus}}
async function handleStatusChange(id: number, status: number) {
  await set{{.EntityName}}StatusApi(id, status);
  ElMessage.success('状态变更成功');
  loadData();
}
{{end}}
function handlePageChange(page: number) {
  queryParams.value.page = page;
  loadData();
}

function handleSizeChange(size: number) {
  queryParams.value.pageSize = size;
  queryParams.value.page = 1;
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
    <el-card class="mb-4">
      <el-form :inline="true">{{range .QueryColumns}}{{if eq .FormMode "Input"}}
        <el-form-item label="{{.Dc}}">
          <el-input v-model="queryParams.{{.TsName}}" clearable placeholder="请输入{{.Dc}}" />
        </el-form-item>{{else if eq .FormMode "InputNumber"}}
        <el-form-item label="{{.Dc}}">
          <el-input-number v-model="queryParams.{{.TsName}}" placeholder="请输入{{.Dc}}" />
        </el-form-item>{{else if isSelectFormMode .FormMode}}
        <el-form-item label="{{.Dc}}">
          <el-select v-model="queryParams.{{.TsName}}" clearable placeholder="请选择{{.Dc}}">
          </el-select>
        </el-form-item>{{else if eq .FormMode "TimeRange"}}
        <el-form-item label="{{.Dc}}">
          <el-date-picker v-model="queryParams.{{.TsName}}" type="datetimerange" />
        </el-form-item>{{else if eq .FormMode "DateRange"}}
        <el-form-item label="{{.Dc}}">
          <el-date-picker v-model="queryParams.{{.TsName}}" type="daterange" />
        </el-form-item>{{else if eq .FormMode "Date"}}
        <el-form-item label="{{.Dc}}">
          <el-date-picker v-model="queryParams.{{.TsName}}" type="date" />
        </el-form-item>{{else if eq .FormMode "Time"}}
        <el-form-item label="{{.Dc}}">
          <el-date-picker v-model="queryParams.{{.TsName}}" type="datetime" />
        </el-form-item>{{else}}
        <el-form-item label="{{.Dc}}">
          <el-input v-model="queryParams.{{.TsName}}" clearable placeholder="请输入{{.Dc}}" />
        </el-form-item>{{end}}{{end}}
        <el-form-item>
          <el-button type="primary" @click="handleSearch">查询</el-button>
          <el-button @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </el-card>
    <el-card>
      <div class="mb-4">
        <el-button type="primary" @click="handleAdd">新增</el-button>
      </div>
      <el-table v-loading="loading" :data="dataSource" row-key="id">{{range .ListColumns}}{{if eq .Name "status"}}
        <el-table-column label="{{.Dc}}" prop="{{.TsName}}"{{if .Width}} width="{{.Width}}"{{end}}{{if ne .Align "left"}} align="{{.Align}}"{{end}}>
          <template #default="{ row }">
            <el-switch :model-value="row.status === 1" @change="handleStatusChange(row.id, row.status === 1 ? 2 : 1)" />
          </template>
        </el-table-column>{{else}}
        <el-table-column label="{{.Dc}}" prop="{{.TsName}}"{{if .Width}} width="{{.Width}}"{{end}}{{if ne .Align "left"}} align="{{.Align}}"{{end}} />{{end}}{{end}}
        <el-table-column label="操作" width="150">
          <template #default="{ row }">
            <el-button type="primary" link size="small" @click="handleEdit(row)">编辑</el-button>
            <el-button type="danger" link size="small" @click="handleDelete([row.id])">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-pagination class="mt-4" :current-page="queryParams.page" :page-size="queryParams.pageSize" :total="total" layout="total, sizes, prev, pager, next" @current-change="handlePageChange" @size-change="handleSizeChange" />
    </el-card>
    <EditModal v-model:visible="editModalVisible" :record="editRecord" @success="handleEditSuccess" />
  </div>
</template>
