<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  type AppApi,
  deleteAppApi,
  getAppListApi,
  saveAppApi,
  setAppStatusApi,
} from "#/api/system/app";

defineOptions({ name: "AppManagement" });

const loading = ref(false);
const items = ref<AppApi.Item[]>([]);
const editOpen = ref(false);
const filters = reactive({
  code: "",
  name: "",
  status: undefined as number | undefined,
});
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const form = reactive({
  code: "",
  id: "",
  name: "",
  remark: "",
  status: 1,
  type: "web",
});

const columns = [
  { dataIndex: "name", title: "应用名称", width: 180 },
  { dataIndex: "code", title: "应用编码", width: 180 },
  { dataIndex: "type", title: "类型", width: 100 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 190 },
];

async function loadData() {
  loading.value = true;
  try {
    const res = await getAppListApi({
      code: filters.code || undefined,
      name: filters.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: filters.status,
    });
    items.value = res.items;
    pagination.total = res.total;
  } finally {
    loading.value = false;
  }
}

function resetForm() {
  form.code = "";
  form.id = "";
  form.name = "";
  form.remark = "";
  form.status = 1;
  form.type = "web";
}

function openCreate() {
  resetForm();
  editOpen.value = true;
}

function openEdit(record: AppApi.Item) {
  form.code = record.code;
  form.id = record.id;
  form.name = record.name;
  form.remark = record.remark;
  form.status = record.status;
  form.type = record.type;
  editOpen.value = true;
}

async function handleSave() {
  if (!form.name.trim() || !form.code.trim()) {
    message.warning("请填写应用名称和编码");
    return;
  }
  await saveAppApi(form);
  message.success("应用已保存");
  editOpen.value = false;
  await loadData();
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  filters.code = "";
  filters.name = "";
  filters.status = undefined;
  handleSearch();
}

function handleDelete(record: AppApi.Item) {
  Modal.confirm({
    content: `确认删除应用 ${record.name}？`,
    title: "删除应用",
    async onOk() {
      await deleteAppApi([record.id]);
      message.success("应用已删除");
      await loadData();
    },
  });
}

async function handleStatus(record: AppApi.Item) {
  await setAppStatusApi(record.id, record.status === 1 ? 2 : 1);
  message.success("状态已更新");
  await loadData();
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="名称">
          <a-input v-model:value="filters.name" allow-clear placeholder="应用名称" />
        </a-form-item>
        <a-form-item label="编码">
          <a-input v-model:value="filters.code" allow-clear placeholder="应用编码" />
        </a-form-item>
        <a-form-item label="状态">
          <a-select
            v-model:value="filters.status"
            :style="{ width: '120px' }"
            allow-clear
            placeholder="状态"
          >
            <a-select-option :value="1">启用</a-select-option>
            <a-select-option :value="2">停用</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">查询</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">应用管理</span>
        <a-button v-access:code="'system:app:add'" type="primary" @click="openCreate">
          新增应用
        </a-button>
      </div>
      <a-table
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
          showSizeChanger: true,
        }"
        row-key="id"
        @change="
          (p: any) => {
            pagination.current = p.current || 1;
            pagination.pageSize = p.pageSize || 10;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : 'default'">
              {{ record.status === 1 ? "启用" : "停用" }}
            </a-tag>
          </template>
          <template v-if="column.key === 'action'">
            <a-button
              v-access:code="'system:app:edit'"
              size="small"
              type="link"
              @click="openEdit(record)"
            >
              编辑
            </a-button>
            <a-button
              v-access:code="'system:app:status'"
              size="small"
              type="link"
              @click="handleStatus(record)"
            >
              {{ record.status === 1 ? "停用" : "启用" }}
            </a-button>
            <a-button
              v-access:code="'system:app:delete'"
              danger
              size="small"
              type="link"
              @click="handleDelete(record)"
            >
              删除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal v-model:open="editOpen" title="应用信息" @ok="handleSave">
      <a-form :label-col="{ span: 5 }">
        <a-form-item label="应用名称" required>
          <a-input v-model:value="form.name" />
        </a-form-item>
        <a-form-item label="应用编码" required>
          <a-input v-model:value="form.code" :disabled="Boolean(form.id)" />
        </a-form-item>
        <a-form-item label="类型">
          <a-select v-model:value="form.type">
            <a-select-option value="web">Web</a-select-option>
            <a-select-option value="mobile">Mobile</a-select-option>
            <a-select-option value="api">API</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="状态">
          <a-radio-group v-model:value="form.status">
            <a-radio :value="1">启用</a-radio>
            <a-radio :value="2">停用</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="form.remark" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
