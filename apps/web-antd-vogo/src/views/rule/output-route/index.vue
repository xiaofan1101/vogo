<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  deleteRuleOutputRouteApi,
  editRuleOutputRouteApi,
  getRuleOutputRouteListApi,
  getRuleOutputSourceListApi,
  type RuleApi,
  setRuleOutputRouteStatusApi,
} from "#/api/rule/rule";

defineOptions({ name: "RuleOutputRoute" });

const sinkTypes = [
  { label: "HTTP Webhook", value: "http" },
  { label: "Kafka", value: "kafka" },
  { label: "Feishu/Lark", value: "feishu" },
  { label: "日志", value: "log" },
];

const routeTemplates: Record<string, Record<string, any>> = {
  feishu: { messageTemplate: "规则告警：{{message}}" },
  http: { path: "", timeoutSeconds: 5 },
  kafka: { keyTemplate: "{{eventType}}", topic: "risk-alerts" },
  lark: { messageTemplate: "Rule alert: {{message}}" },
  log: { messageTemplate: "{{message}}" },
};

const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<RuleApi.OutputRouteItem[]>([]);
const sinks = ref<RuleApi.OutputSourceItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({
  keyword: "",
  sinkType: undefined as string | undefined,
  status: undefined as number | undefined,
});
const form = reactive<RuleApi.OutputRouteEditParams>({
  code: "",
  config: routeTemplates.feishu,
  name: "",
  sinkId: 0,
  status: 1,
});
const configText = ref(JSON.stringify(routeTemplates.feishu, null, 2));

const sinkOptions = computed(() =>
  sinks.value.map((item) => ({
    label: `${item.name}（${item.code} / ${item.sinkType}）`,
    value: item.id,
  })),
);

const selectedSinkType = computed(
  () => sinks.value.find((item) => item.id === form.sinkId)?.sinkType ?? "feishu",
);

const columns = [
  { dataIndex: "name", title: "任务名称" },
  { dataIndex: "code", title: "routeCode", width: 160 },
  { dataIndex: "sinkCode", title: "数据输出", width: 150 },
  { dataIndex: "sinkType", title: "类型", width: 120 },
  { dataIndex: "status", title: "状态", width: 90 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 200 },
];

function currentConfig() {
  try {
    return JSON.parse(configText.value || "{}");
  } catch {
    message.error("配置必须是合法 JSON");
    return null;
  }
}

function applySinkTemplate(sinkId: number) {
  form.sinkId = sinkId;
  const template = routeTemplates[selectedSinkType.value] ?? {};
  form.config = template;
  configText.value = JSON.stringify(template, null, 2);
}

async function loadSinks() {
  const data = await getRuleOutputSourceListApi({ page: 1, pageSize: 100, status: 1 });
  sinks.value = data.items;
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getRuleOutputRouteListApi({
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
  const firstSink = sinks.value[0];
  Object.assign(form, {
    code: "",
    id: undefined,
    name: "",
    remark: "",
    sinkId: firstSink?.id ?? 0,
    status: 1,
  });
  applySinkTemplate(form.sinkId);
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: RuleApi.OutputRouteItem) {
  Object.assign(form, record);
  configText.value = JSON.stringify(record.config ?? {}, null, 2);
  editOpen.value = true;
}

async function handleSave() {
  const config = currentConfig();
  if (!config) return;
  saving.value = true;
  try {
    await editRuleOutputRouteApi({ ...form, config, eventType: "" });
    message.success("操作成功");
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

async function handleStatus(record: RuleApi.OutputRouteItem) {
  await setRuleOutputRouteStatusApi(record.id, record.status === 1 ? 0 : 1);
  message.success("操作成功");
  await loadData();
}

function handleDelete(record: RuleApi.OutputRouteItem) {
  Modal.confirm({
    content: `确定要删除输出任务"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteRuleOutputRouteApi([record.id]);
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
  await loadSinks();
  await loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <a-space>
          <a-input
            v-model:value="searchForm.keyword"
            allow-clear
            placeholder="搜索任务名称/routeCode"
          />
          <a-select
            v-model:value="searchForm.sinkType"
            :options="sinkTypes"
            allow-clear
            placeholder="数据输出类型"
            style="width: 160px"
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
        <a-button type="primary" @click="handleAdd">新增输出任务</a-button>
      </div>
      <a-alert
        class="mb-4"
        message="输出任务决定规则命中后的具体投递目标。输出配置 JSON 是任务级投递参数：Kafka 写 topic/keyTemplate，飞书写 messageTemplate，HTTP 写 path/timeoutSeconds；规则动作填 routeCode 后会按这里投递。"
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
      title="输出任务配置"
      width="780px"
      @ok="handleSave"
    >
      <a-form :label-col="{ span: 5 }" :wrapper-col="{ span: 18 }">
        <a-form-item label="名称" required><a-input v-model:value="form.name" /></a-form-item>
        <a-form-item label="routeCode" required>
          <a-input v-model:value="form.code" placeholder="如 high-risk-lark" />
        </a-form-item>
        <a-form-item label="数据输出" required>
          <a-select
            v-model:value="form.sinkId"
            :options="sinkOptions"
            @change="applySinkTemplate"
          />
        </a-form-item>
        <a-form-item label="输出配置 JSON">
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
        <a-button @click="editOpen = false">取消</a-button>
        <a-button :loading="saving" type="primary" @click="handleSave">保存</a-button>
      </template>
    </a-modal>
  </div>
</template>
