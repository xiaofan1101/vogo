<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  deleteRuleDataSourceApi,
  editRuleDataSourceApi,
  getRuleDataSourceListApi,
  type RuleApi,
  setRuleDataSourceStatusApi,
  testRuleDataSourceApi,
} from "#/api/rule/rule";

defineOptions({ name: "RuleDataSource" });

const sourceTypes = [
  { label: "HTTP", value: "http" },
  { label: "Kafka", value: "kafka" },
  { label: "S3", value: "s3" },
  { label: "日志", value: "log" },
  { label: "手动", value: "manual" },
];

const configExamples: Record<string, Record<string, any>> = {
  http: { description: "POST /api/v1/rule/ingest", token: "" },
  kafka: { brokers: ["127.0.0.1:9092"], sasl: { password: "", username: "" }, tls: false },
  log: { basePath: "./logs" },
  manual: { description: "后台手工触发" },
  s3: { accessKey: "", endpoint: "https://s3.example.com", region: "us-east-1", secretKey: "" },
};

const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<RuleApi.DataSourceItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({
  keyword: "",
  sourceType: undefined as string | undefined,
  status: undefined as number | undefined,
});
const form = reactive<RuleApi.DataSourceEditParams>({
  code: "",
  config: configExamples.http,
  eventType: "custom.event",
  name: "",
  sourceType: "http",
  status: 1,
});
const configText = ref(JSON.stringify(configExamples.http, null, 2));

const columns = [
  { dataIndex: "name", title: "数据输入名称" },
  { dataIndex: "code", title: "编码", width: 160 },
  { dataIndex: "sourceType", title: "类型", width: 110 },
  { dataIndex: "eventType", title: "默认事件模型", width: 180 },
  { dataIndex: "status", title: "状态", width: 90 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 220 },
];

function currentConfig() {
  try {
    return JSON.parse(configText.value || "{}");
  } catch {
    message.error("配置必须是合法 JSON");
    return null;
  }
}

function applyTypeTemplate(sourceType: string) {
  form.sourceType = sourceType;
  form.config = configExamples[sourceType] ?? {};
  configText.value = JSON.stringify(form.config, null, 2);
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getRuleDataSourceListApi({
      keyword: searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      sourceType: searchForm.sourceType,
      status: searchForm.status,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function resetForm() {
  Object.assign(form, {
    code: "",
    eventType: "custom.event",
    id: undefined,
    name: "",
    remark: "",
    sourceType: "http",
    status: 1,
  });
  applyTypeTemplate("http");
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: RuleApi.DataSourceItem) {
  Object.assign(form, record);
  configText.value = JSON.stringify(record.config ?? {}, null, 2);
  editOpen.value = true;
}

async function handleSave() {
  const config = currentConfig();
  if (!config) return;
  saving.value = true;
  try {
    await editRuleDataSourceApi({ ...form, config });
    message.success("操作成功");
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

async function handleTest() {
  const config = currentConfig();
  if (!config) return;
  const res = await testRuleDataSourceApi({ config, sourceType: form.sourceType });
  if (res.success) message.success(res.message);
  else message.error(res.message);
}

async function handleStatus(record: RuleApi.DataSourceItem) {
  await setRuleDataSourceStatusApi(record.id, record.status === 1 ? 0 : 1);
  message.success("操作成功");
  await loadData();
}

function handleDelete(record: RuleApi.DataSourceItem) {
  Modal.confirm({
    content: `确定要删除数据输入"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteRuleDataSourceApi([record.id]);
      message.success("操作成功");
      await loadData();
    },
  });
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <a-space>
          <a-input v-model:value="searchForm.keyword" allow-clear placeholder="搜索名称/编码" />
          <a-select
            v-model:value="searchForm.sourceType"
            :options="sourceTypes"
            allow-clear
            placeholder="数据输入类型"
            style="width: 140px"
          />
          <a-select
            v-model:value="searchForm.status"
            allow-clear
            placeholder="状态"
            style="width: 120px"
          >
            <a-select-option :value="1">启用</a-select-option>
            <a-select-option :value="0">停用</a-select-option>
          </a-select>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
        </a-space>
        <a-button type="primary" @click="handleAdd">新增数据输入</a-button>
      </div>
      <a-alert
        class="mb-4"
        message="数据输入只保存连接配置。Kafka 的 topic/groupId、S3 的 bucket/prefix、日志 path 等真正消费目标请到「输入任务」里配置。token、secretKey 等敏感字段会 AES 加密存储，编辑时显示 ****** 表示保留原值。"
        show-icon
        type="info"
      />
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
          showSizeChanger: true,
        }"
        row-key="id"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'sourceType'">
            <a-tag color="blue">{{ String(record.sourceType).toUpperCase() }}</a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : 'default'">
              {{ record.status === 1 ? "启用" : "停用" }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space>
              <a-button size="small" type="link" @click="handleEdit(record)">编辑</a-button>
              <a-button size="small" type="link" @click="handleStatus(record)">
                {{ record.status === 1 ? "停用" : "启用" }}
              </a-button>
              <a-button danger size="small" type="link" @click="handleDelete(record)">
                删除
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal
      v-model:open="editOpen"
      :confirm-loading="saving"
      title="数据输入配置"
      width="760px"
      @ok="handleSave"
    >
      <a-form :label-col="{ span: 5 }" :wrapper-col="{ span: 18 }">
        <a-form-item label="名称" required><a-input v-model:value="form.name" /></a-form-item>
        <a-form-item label="编码" required><a-input v-model:value="form.code" /></a-form-item>
        <a-form-item label="类型" required>
          <a-select
            v-model:value="form.sourceType"
            :options="sourceTypes"
            @change="applyTypeTemplate"
          />
        </a-form-item>
        <a-form-item label="默认事件模型" required>
          <a-input v-model:value="form.eventType" placeholder="如 security.request" />
        </a-form-item>
        <a-form-item label="配置 JSON">
          <a-textarea v-model:value="configText" :auto-size="{ minRows: 8, maxRows: 14 }" />
        </a-form-item>
        <a-form-item label="状态">
          <a-switch v-model:checked="form.status" :checked-value="1" :un-checked-value="0" />
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="form.remark" :auto-size="{ minRows: 2, maxRows: 4 }" />
        </a-form-item>
      </a-form>
      <template #footer>
        <a-button @click="handleTest">测试配置</a-button>
        <a-button @click="editOpen = false">取消</a-button>
        <a-button :loading="saving" type="primary" @click="handleSave">保存</a-button>
      </template>
    </a-modal>
  </div>
</template>
