<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  deleteRuleOutputSourceApi,
  editRuleOutputSourceApi,
  getRuleOutputSourceListApi,
  type RuleApi,
  setRuleOutputSourceStatusApi,
  testRuleOutputSourceApi,
} from "#/api/rule/rule";

defineOptions({ name: "RuleOutputSource" });

const sinkTypes = [
  { label: "HTTP Webhook", value: "http" },
  { label: "Kafka", value: "kafka" },
  { label: "Feishu/Lark 飞书群机器人", value: "feishu" },
  { label: "Lark", value: "lark" },
  { label: "日志", value: "log" },
];

const configExamples: Record<string, Record<string, any>> = {
  feishu: {
    messageTemplate: "规则告警：{{message}}",
    secret: "",
    webhook: "https://open.feishu.cn/open-apis/bot/v2/hook/xxxx",
  },
  http: { baseUrl: "https://example.com", headers: { Authorization: "" }, timeoutSeconds: 5 },
  kafka: { brokers: ["127.0.0.1:9092"], timeoutSeconds: 5 },
  lark: {
    messageTemplate: "Rule alert: {{message}}",
    secret: "",
    webhook: "https://open.larksuite.com/open-apis/bot/v2/hook/xxxx",
  },
  log: { level: "warning" },
};

const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<RuleApi.OutputSourceItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({
  keyword: "",
  sinkType: undefined as string | undefined,
  status: undefined as number | undefined,
});
const form = reactive<RuleApi.OutputSourceEditParams>({
  code: "",
  config: configExamples.feishu,
  name: "",
  sinkType: "feishu",
  status: 1,
});
const configText = ref(JSON.stringify(configExamples.feishu, null, 2));
const testMessage = ref("Vogo 规则引擎测试告警");

const columns = [
  { dataIndex: "name", title: "数据输出名称" },
  { dataIndex: "code", title: "编码", width: 160 },
  { dataIndex: "sinkType", title: "类型", width: 130 },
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

function applyTypeTemplate(sinkType: string) {
  form.sinkType = sinkType;
  form.config = configExamples[sinkType] ?? {};
  configText.value = JSON.stringify(form.config, null, 2);
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getRuleOutputSourceListApi({
      keyword: searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      sinkType: searchForm.sinkType,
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
    id: undefined,
    name: "",
    remark: "",
    sinkType: "feishu",
    status: 1,
  });
  applyTypeTemplate("feishu");
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: RuleApi.OutputSourceItem) {
  Object.assign(form, record);
  configText.value = JSON.stringify(record.config ?? {}, null, 2);
  editOpen.value = true;
}

async function handleSave() {
  const config = currentConfig();
  if (!config) return;
  saving.value = true;
  try {
    await editRuleOutputSourceApi({ ...form, config });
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
  const res = await testRuleOutputSourceApi({
    config,
    message: testMessage.value,
    sinkType: form.sinkType,
  });
  if (res.success) message.success(res.message);
  else message.error(res.message);
}

async function handleStatus(record: RuleApi.OutputSourceItem) {
  await setRuleOutputSourceStatusApi(record.id, record.status === 1 ? 0 : 1);
  message.success("操作成功");
  await loadData();
}

function handleDelete(record: RuleApi.OutputSourceItem) {
  Modal.confirm({
    content: `确定要删除数据输出"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteRuleOutputSourceApi([record.id]);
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
            v-model:value="searchForm.sinkType"
            :options="sinkTypes"
            allow-clear
            placeholder="数据输出类型"
            style="width: 180px"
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
        <a-button type="primary" @click="handleAdd">新增数据输出</a-button>
      </div>
      <a-alert
        class="mb-4"
        message="数据输出只保存输出连接配置。Kafka topic、消息模板、HTTP path 等具体投递目标请到「输出任务」里配置。webhook、secret、Authorization 等敏感字段会 AES 加密存储，编辑时显示 ****** 表示保留原值。"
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
          <template v-if="column.dataIndex === 'sinkType'">
            <a-tag color="purple">{{ String(record.sinkType).toUpperCase() }}</a-tag>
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
      title="数据输出配置"
      width="760px"
      @ok="handleSave"
    >
      <a-form :label-col="{ span: 5 }" :wrapper-col="{ span: 18 }">
        <a-form-item label="名称" required><a-input v-model:value="form.name" /></a-form-item>
        <a-form-item label="编码" required><a-input v-model:value="form.code" /></a-form-item>
        <a-form-item label="类型" required>
          <a-select
            v-model:value="form.sinkType"
            :options="sinkTypes"
            @change="applyTypeTemplate"
          />
        </a-form-item>
        <a-form-item label="配置 JSON">
          <a-textarea v-model:value="configText" :auto-size="{ minRows: 8, maxRows: 14 }" />
        </a-form-item>
        <a-form-item label="测试消息"><a-input v-model:value="testMessage" /></a-form-item>
        <a-form-item label="状态">
          <a-switch v-model:checked="form.status" :checked-value="1" :un-checked-value="0" />
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="form.remark" :auto-size="{ minRows: 2, maxRows: 4 }" />
        </a-form-item>
      </a-form>
      <template #footer>
        <a-button @click="handleTest">发送测试</a-button>
        <a-button @click="editOpen = false">取消</a-button>
        <a-button :loading="saving" type="primary" @click="handleSave">保存</a-button>
      </template>
    </a-modal>
  </div>
</template>
