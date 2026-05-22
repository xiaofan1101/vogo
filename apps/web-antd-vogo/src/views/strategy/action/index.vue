<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message } from "ant-design-vue";

import {
  deleteStrategyActionApi,
  editStrategyActionApi,
  getStrategyActionListApi,
  setStrategyActionStatusApi,
  type StrategyApi,
} from "#/api/strategy/strategy";

defineOptions({ name: "StrategyActionList" });

const actions = ref<StrategyApi.ActionDefinition[]>([]);
const loading = ref(false);
const editOpen = ref(false);
const paramJson = ref("{}");
const configJson = ref("{}");
const searchForm = reactive({ group: "", keyword: "", status: -1 });
const form = reactive<StrategyApi.ActionDefinitionEditParams>({
  actionType: "",
  asyncOnly: false,
  configSchema: {},
  description: "",
  executorType: "output.send",
  group: "custom",
  paramSchema: {},
  remark: "",
  scope: "tenant",
  status: 1,
  title: "",
});

const executorOptions = [
  "output.send",
  "webhook.call",
  "system.write_log",
  "security.block_ip",
  "security.lock_account",
  "security.write_event",
  "risk.deny",
  "risk.review",
  "risk.challenge",
  "member.add_points",
  "member.deduct_points",
].map((value) => ({ label: value, value }));

const columns = [
  { dataIndex: "title", title: "动作名称" },
  { dataIndex: "actionType", title: "动作类型", width: 220 },
  { dataIndex: "executorType", title: "执行器类型", width: 180 },
  { dataIndex: "group", title: "分组", width: 110 },
  { dataIndex: "scope", title: "作用域", width: 100 },
  { dataIndex: "asyncOnly", title: "异步", width: 80 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "action", fixed: "right", title: "操作", width: 180 },
];

function resetForm() {
  Object.assign(form, {
    actionType: "",
    asyncOnly: false,
    configSchema: {},
    description: "",
    executorType: "output.send",
    group: "custom",
    id: undefined,
    paramSchema: { message: "string", outputCode: "string" },
    remark: "",
    scope: "tenant",
    status: 1,
    title: "",
  });
  paramJson.value = JSON.stringify(form.paramSchema, null, 2);
  configJson.value = JSON.stringify(form.configSchema, null, 2);
}

async function loadData() {
  loading.value = true;
  try {
    actions.value = await getStrategyActionListApi(searchForm);
  } finally {
    loading.value = false;
  }
}

function handleCreate() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: StrategyApi.ActionDefinition) {
  Object.assign(form, {
    actionType: record.actionType,
    asyncOnly: record.asyncOnly,
    configSchema: record.configSchema ?? {},
    description: record.description,
    executorType: record.executorType || record.actionType,
    group: record.group,
    id: record.id,
    paramSchema: record.paramSchema ?? {},
    remark: record.remark ?? "",
    scope: record.scope || "tenant",
    status: record.status,
    title: record.title,
  });
  paramJson.value = JSON.stringify(form.paramSchema, null, 2);
  configJson.value = JSON.stringify(form.configSchema ?? {}, null, 2);
  editOpen.value = true;
}

async function handleSubmit() {
  try {
    form.paramSchema = JSON.parse(paramJson.value || "{}") as Record<string, string>;
    form.configSchema = JSON.parse(configJson.value || "{}") as Record<string, any>;
  } catch {
    message.error("参数模型或配置模型 JSON 格式不正确");
    return;
  }
  await editStrategyActionApi(form);
  message.success("保存成功");
  editOpen.value = false;
  await loadData();
}

async function handleDelete(record: StrategyApi.ActionDefinition) {
  await deleteStrategyActionApi([record.id]);
  message.success("删除成功");
  await loadData();
}

async function handleStatus(record: StrategyApi.ActionDefinition, checked: boolean) {
  const status = checked ? 1 : 0;
  await setStrategyActionStatusApi(record.id, status);
  record.status = status;
  message.success("操作成功");
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <a-card>
      <a-space class="mb-4" wrap>
        <a-input v-model:value="searchForm.keyword" allow-clear placeholder="搜索动作名称/类型" />
        <a-input v-model:value="searchForm.group" allow-clear placeholder="分组" />
        <a-select v-model:value="searchForm.status" :style="{ width: '120px' }">
          <a-select-option :value="-1">全部状态</a-select-option>
          <a-select-option :value="1">启用</a-select-option>
          <a-select-option :value="0">停用</a-select-option>
        </a-select>
        <a-button @click="loadData">查询</a-button>
        <a-button type="primary" @click="handleCreate">新增动作定义</a-button>
      </a-space>
      <a-table
        :columns="columns"
        :data-source="actions"
        :loading="loading"
        row-key="id"
        size="small"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'scope'">
            <a-tag :color="record.scope === 'platform' ? 'blue' : 'green'">
              {{ record.scope === "platform" ? "平台" : "租户" }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'asyncOnly'">
            <a-tag v-if="record.asyncOnly" color="orange">异步</a-tag>
            <a-tag v-else>同步</a-tag>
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
              <a-popconfirm title="确认删除该动作定义？" @confirm="handleDelete(record)">
                <a-button danger size="small" type="link">删除</a-button>
              </a-popconfirm>
            </a-space>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal v-model:open="editOpen" title="动作定义配置" width="960px" @ok="handleSubmit">
      <a-form :model="form" layout="vertical">
        <a-row :gutter="16">
          <a-col :span="12">
            <a-form-item label="动作名称" required>
              <a-input v-model:value="form.title" />
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item label="动作类型" required>
              <a-input v-model:value="form.actionType" placeholder="如 fraud.notify_review" />
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item label="执行器类型" required>
              <a-select v-model:value="form.executorType" :options="executorOptions" show-search />
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item label="分组" required>
              <a-input v-model:value="form.group" placeholder="如 fraud" />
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
          <a-col :span="6">
            <a-form-item label="仅异步"><a-switch v-model:checked="form.asyncOnly" /></a-form-item>
          </a-col>
          <a-col :span="6">
            <a-form-item label="状态">
              <a-switch v-model:checked="form.status" :checked-value="1" :un-checked-value="0" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-form-item label="参数模型" required>
          <a-textarea v-model:value="paramJson" :auto-size="{ minRows: 6, maxRows: 10 }" />
        </a-form-item>
        <a-form-item label="配置模型">
          <a-textarea v-model:value="configJson" :auto-size="{ minRows: 4, maxRows: 8 }" />
        </a-form-item>
        <a-form-item label="说明">
          <a-textarea v-model:value="form.description" :auto-size="{ minRows: 2, maxRows: 4 }" />
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="form.remark" :auto-size="{ minRows: 2, maxRows: 4 }" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
