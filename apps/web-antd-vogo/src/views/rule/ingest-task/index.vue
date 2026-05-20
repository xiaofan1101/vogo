<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  deleteRuleIngestTaskApi,
  editRuleIngestTaskApi,
  getRuleDataSourceListApi,
  getRuleIngestTaskListApi,
  type RuleApi,
  setRuleIngestTaskStatusApi,
  testRuleIngestTaskApi,
} from "#/api/rule/rule";

defineOptions({ name: "RuleIngestTask" });

const sourceTypes = [
  { label: "Kafka", value: "kafka" },
  { label: "S3", value: "s3" },
  { label: "日志", value: "log" },
  { label: "HTTP", value: "http" },
  { label: "手动", value: "manual" },
];

const taskTemplates: Record<string, Record<string, any>> = {
  http: { token: "", rateLimit: 100 },
  kafka: { groupId: "vogo-rule", maxMessages: 100, pollTimeoutSeconds: 5, topic: "risk-events" },
  log: { maxBytes: 5_242_880, path: "./logs/security-events.jsonl" },
  manual: {},
  s3: { bucket: "logs", maxObjects: 100, prefix: "events/" },
};

const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<RuleApi.IngestTaskItem[]>([]);
const sources = ref<RuleApi.DataSourceItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({
  keyword: "",
  sourceType: undefined as string | undefined,
  status: undefined as number | undefined,
});
const form = reactive<RuleApi.IngestTaskEditParams>({
  code: "",
  config: taskTemplates.kafka,
  name: "",
  sourceId: 0,
  status: 1,
});
const configText = ref(JSON.stringify(taskTemplates.kafka, null, 2));

const sourceOptions = computed(() =>
  sources.value.map((item) => ({
    label: `${item.name}（${item.code} / ${item.sourceType}）`,
    value: item.id,
  })),
);

const selectedSourceType = computed(
  () => sources.value.find((item) => item.id === form.sourceId)?.sourceType ?? "kafka",
);

const columns = [
  { dataIndex: "name", title: "任务名称" },
  { dataIndex: "code", title: "编码", width: 150 },
  { dataIndex: "sourceCode", title: "数据输入", width: 150 },
  { dataIndex: "sourceType", title: "类型", width: 100 },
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

function applySourceTemplate(sourceId: number) {
  form.sourceId = sourceId;
  const template = taskTemplates[selectedSourceType.value] ?? {};
  form.config = template;
  configText.value = JSON.stringify(template, null, 2);
}

async function loadSources() {
  const data = await getRuleDataSourceListApi({ page: 1, pageSize: 100, status: 1 });
  sources.value = data.items;
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getRuleIngestTaskListApi({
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
  const firstSource = sources.value[0];
  Object.assign(form, {
    code: "",
    id: undefined,
    name: "",
    remark: "",
    sourceId: firstSource?.id ?? 0,
    status: 1,
  });
  applySourceTemplate(form.sourceId);
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: RuleApi.IngestTaskItem) {
  Object.assign(form, record);
  configText.value = JSON.stringify(record.config ?? {}, null, 2);
  editOpen.value = true;
}

async function handleSave() {
  const config = currentConfig();
  if (!config) return;
  saving.value = true;
  try {
    const { eventType: _eventType, ...payload } = form;
    await editRuleIngestTaskApi({ ...payload, config });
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
  const res = await testRuleIngestTaskApi({ config, sourceId: form.sourceId });
  if (res.success) message.success(res.message);
  else message.error(res.message);
}

async function handleStatus(record: RuleApi.IngestTaskItem) {
  await setRuleIngestTaskStatusApi(record.id, record.status === 1 ? 0 : 1);
  message.success("操作成功");
  await loadData();
}

function handleDelete(record: RuleApi.IngestTaskItem) {
  Modal.confirm({
    content: `确定要删除输入任务"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteRuleIngestTaskApi([record.id]);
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

onMounted(async () => {
  await loadSources();
  await loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <a-space>
          <a-input v-model:value="searchForm.keyword" allow-clear placeholder="搜索任务名称/编码" />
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
        <a-button type="primary" @click="handleAdd">新增输入任务</a-button>
      </div>
      <a-alert
        class="mb-4"
        message="输入任务负责真正消费数据。输入配置 JSON 是任务级运行参数：Kafka 写 topic/groupId/maxMessages，S3 写 bucket/prefix/maxObjects，日志写 path/maxBytes；事件模型默认继承所选数据输入的默认事件模型。"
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
      title="输入任务配置"
      width="780px"
      @ok="handleSave"
    >
      <a-form :label-col="{ span: 5 }" :wrapper-col="{ span: 18 }">
        <a-form-item label="名称" required><a-input v-model:value="form.name" /></a-form-item>
        <a-form-item label="编码" required>
          <a-input v-model:value="form.code" placeholder="如 risk-kafka-task" />
        </a-form-item>
        <a-form-item label="数据输入" required>
          <a-select
            v-model:value="form.sourceId"
            :options="sourceOptions"
            @change="applySourceTemplate"
          />
        </a-form-item>
        <a-form-item label="输入配置 JSON">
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
