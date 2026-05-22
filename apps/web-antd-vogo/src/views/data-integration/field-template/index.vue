<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message } from "ant-design-vue";

import {
  type DataIntegrationApi,
  deleteDataIntegrationFieldTemplateApi,
  editDataIntegrationFieldTemplateApi,
  getDataIntegrationFieldTemplateListApi,
  setDataIntegrationFieldTemplateStatusApi,
} from "#/api/data-integration/data-integration";

defineOptions({ name: "DataIntegrationFieldTemplate" });

const loading = ref(false);
const editOpen = ref(false);
const schemas = ref<DataIntegrationApi.FieldTemplateItem[]>([]);
const fieldJson = ref("[]");
const exampleJson = ref("[]");
const searchForm = reactive({ keyword: "", status: -1 });
const form = reactive<DataIntegrationApi.FieldTemplateEditParams>({
  eventType: "",
  examples: [],
  fields: [],
  remark: "",
  scope: "tenant",
  status: 1,
  title: "",
});

const columns = [
  { dataIndex: "title", title: "模板名称" },
  { dataIndex: "eventType", title: "模板编码", width: 220 },
  { dataIndex: "scope", title: "作用域", width: 100 },
  { dataIndex: "fields", title: "字段数", width: 90 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { dataIndex: "action", fixed: "right", title: "操作", width: 180 },
];

function resetForm() {
  Object.assign(form, {
    eventType: "",
    examples: [],
    fields: [
      { name: "tenantId", title: "租户ID", type: "string" },
      { name: "payload", title: "原始数据", type: "object" },
    ],
    id: undefined,
    remark: "",
    scope: "tenant",
    status: 1,
    title: "",
  });
  fieldJson.value = JSON.stringify(form.fields, null, 2);
  exampleJson.value = JSON.stringify(form.examples, null, 2);
}

async function loadData() {
  loading.value = true;
  try {
    schemas.value = await getDataIntegrationFieldTemplateListApi(searchForm);
  } finally {
    loading.value = false;
  }
}

function handleCreate() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: DataIntegrationApi.FieldTemplateItem) {
  Object.assign(form, {
    eventType: record.eventType,
    examples: record.examples ?? [],
    fields: record.fields ?? [],
    id: record.id,
    remark: record.remark ?? "",
    scope: record.scope || "tenant",
    status: record.status,
    title: record.title,
  });
  fieldJson.value = JSON.stringify(form.fields, null, 2);
  exampleJson.value = JSON.stringify(form.examples ?? [], null, 2);
  editOpen.value = true;
}

async function handleSubmit() {
  try {
    form.fields = JSON.parse(fieldJson.value || "[]") as DataIntegrationApi.FieldItem[];
    form.examples = JSON.parse(exampleJson.value || "[]") as Record<string, any>[];
  } catch {
    message.error("字段列表或示例 JSON 格式不正确");
    return;
  }
  await editDataIntegrationFieldTemplateApi(form);
  message.success("保存成功");
  editOpen.value = false;
  await loadData();
}

async function handleDelete(record: DataIntegrationApi.FieldTemplateItem) {
  await deleteDataIntegrationFieldTemplateApi([record.id]);
  message.success("删除成功");
  await loadData();
}

async function handleStatus(record: DataIntegrationApi.FieldTemplateItem, checked: boolean) {
  const status = checked ? 1 : 0;
  await setDataIntegrationFieldTemplateStatusApi(record.id, status);
  record.status = status;
  message.success("操作成功");
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <a-card>
      <a-space class="mb-4" wrap>
        <a-input v-model:value="searchForm.keyword" allow-clear placeholder="搜索模板名称/编码" />
        <a-select v-model:value="searchForm.status" :style="{ width: '120px' }">
          <a-select-option :value="-1">全部状态</a-select-option>
          <a-select-option :value="1">启用</a-select-option>
          <a-select-option :value="0">停用</a-select-option>
        </a-select>
        <a-button @click="loadData">查询</a-button>
        <a-button type="primary" @click="handleCreate">新增字段模板</a-button>
      </a-space>
      <a-table
        :columns="columns"
        :data-source="schemas"
        :loading="loading"
        row-key="id"
        size="small"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'fields'">{{ record.fields?.length ?? 0 }}</template>
          <template v-else-if="column.dataIndex === 'scope'">
            <a-tag :color="record.scope === 'platform' ? 'blue' : 'green'">
              {{ record.scope === "platform" ? "平台" : "租户" }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-switch
              :checked="record.status === 1"
              @change="(checked: boolean) => handleStatus(record, checked)"
            />
          </template>
          <template v-else-if="column.dataIndex === 'action'">
            <a-space>
              <a-button size="small" type="link" @click="handleEdit(record)">编辑</a-button>
              <a-popconfirm title="确认删除该字段模板？" @confirm="handleDelete(record)">
                <a-button danger size="small" type="link">删除</a-button>
              </a-popconfirm>
            </a-space>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal v-model:open="editOpen" title="字段模板配置" width="960px" @ok="handleSubmit">
      <a-form :model="form" layout="vertical">
        <a-row :gutter="16">
          <a-col :span="12">
            <a-form-item label="模板名称" required>
              <a-input v-model:value="form.title" />
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item label="模板编码" required>
              <a-input v-model:value="form.eventType" placeholder="如 order.paid" />
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item label="作用域">
              <a-radio-group v-model:value="form.scope">
                <a-radio value="tenant">当前租户</a-radio>
                <a-radio value="platform">平台全局</a-radio>
              </a-radio-group>
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item label="状态">
              <a-switch v-model:checked="form.status" :checked-value="1" :un-checked-value="0" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-form-item label="字段列表" required>
          <a-textarea v-model:value="fieldJson" :auto-size="{ minRows: 8, maxRows: 14 }" />
        </a-form-item>
        <a-form-item label="示例 Payload">
          <a-textarea v-model:value="exampleJson" :auto-size="{ minRows: 4, maxRows: 8 }" />
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="form.remark" :auto-size="{ minRows: 2, maxRows: 4 }" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
