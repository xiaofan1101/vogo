<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  type DataIntegrationApi,
  getDataIntegrationFieldTemplateListApi,
} from "#/api/data-integration/data-integration";
import {
  deleteStrategyApi,
  deleteStrategySetApi,
  editStrategyApi,
  editStrategySetApi,
  getStrategyActionListApi,
  getStrategyListApi,
  getStrategySetListApi,
  type StrategyApi,
  setStrategySetStatusApi,
  setStrategyStatusApi,
  testStrategyApi,
} from "#/api/strategy/strategy";

defineOptions({ name: "StrategyList" });

type Logic = "AND" | "OR";

interface ConditionRow {
  field: string;
  id: number;
  operator: string;
  value: string;
}

interface ConditionGroup {
  conditions: ConditionRow[];
  id: number;
  logic: Logic;
  name: string;
}

interface ActionDraft {
  actionParamsText: string;
  actionType: string;
  id: number;
  sort: number;
  status: number;
}

const loading = ref(false);
const setLoading = ref(false);
const editOpen = ref(false);
const setEditOpen = ref(false);
const activeTab = ref("rules");
const dataSource = ref<StrategyApi.Item[]>([]);
const setSource = ref<StrategyApi.StrategySetItem[]>([]);
const eventSchemas = ref<DataIntegrationApi.FieldTemplateItem[]>([]);
const actionDefinitions = ref<StrategyApi.ActionDefinition[]>([]);
const selectedRowKeys = ref<string[]>([]);
const rootLogic = ref<Logic>("AND");
const conditionGroups = ref<ConditionGroup[]>([]);
const actionDrafts = ref<ActionDraft[]>([]);
const testContext = ref(
  '{"tenantId":"default","riskScore":90,"path":"/api/v1/admin/member/list","sourceIp":"127.0.0.1"}',
);

const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const setPagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({
  eventType: "",
  keyword: "",
  setId: undefined as string | undefined,
  status: undefined as number | undefined,
});
const setSearch = reactive({ keyword: "", scene: "", status: undefined as number | undefined });

const formState = reactive<StrategyApi.EditParams>({
  actions: [],
  code: "",
  conditionExpression: "true",
  conditionJson: {},
  decision: "allow",
  decisionType: "sync",
  eventType: "security.request",
  name: "",
  priority: 0,
  remark: "",
  scope: "tenant",
  setId: undefined,
  status: 1,
  stopOnMatch: true,
});

const setForm = reactive<StrategyApi.StrategySetEditParams>({
  code: "",
  name: "",
  remark: "",
  scene: "risk",
  scope: "tenant",
  sort: 0,
  status: 1,
});

const operatorOptions = [
  { label: "等于", value: "==" },
  { label: "不等于", value: "!=" },
  { label: "大于", value: ">" },
  { label: "大于等于", value: ">=" },
  { label: "小于", value: "<" },
  { label: "小于等于", value: "<=" },
  { label: "包含", value: "contains" },
  { label: "不包含", value: "notContains" },
  { label: "开头匹配", value: "startsWith" },
  { label: "开头不匹配", value: "notStartsWith" },
  { label: "结尾匹配", value: "endsWith" },
  { label: "结尾不匹配", value: "notEndsWith" },
  { label: "正则匹配", value: "matches" },
  { label: "正则不匹配", value: "notMatches" },
  { label: "在列表内", value: "in" },
  { label: "不在列表内", value: "notIn" },
  { label: "区间内", value: "between" },
  { label: "区间外", value: "notBetween" },
  { label: "长度等于", value: "lengthEq" },
  { label: "长度大于", value: "lengthGt" },
  { label: "长度大于等于", value: "lengthGte" },
  { label: "长度小于", value: "lengthLt" },
  { label: "长度小于等于", value: "lengthLte" },
  { label: "IP 属于 CIDR", value: "ipInCidr" },
  { label: "IP 不属于 CIDR", value: "notIpInCidr" },
  { label: "为空", value: "empty" },
  { label: "不为空", value: "notEmpty" },
];

const columns = [
  { dataIndex: "name", title: "策略名称", width: 180 },
  { dataIndex: "eventType", title: "事件模型", width: 160 },
  { dataIndex: "decision", title: "决策", width: 100 },
  { dataIndex: "priority", title: "优先级", width: 90 },
  { dataIndex: "conditionExpression", title: "CEL 条件", ellipsis: true },
  { dataIndex: "status", title: "状态", width: 100 },
  { fixed: "right" as const, key: "action", title: "操作", width: 180 },
];

const setColumns = [
  { dataIndex: "name", title: "策略集", width: 180 },
  { dataIndex: "scene", title: "场景", width: 120 },
  { dataIndex: "scope", title: "作用域", width: 100 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "remark", title: "说明", ellipsis: true },
  { fixed: "right" as const, key: "action", title: "操作", width: 150 },
];

const currentSchema = computed(() =>
  eventSchemas.value.find((item) => item.eventType === formState.eventType),
);
const currentFields = computed(() => currentSchema.value?.fields ?? []);
const eventOptions = computed(() =>
  eventSchemas.value.map((item) => ({
    label: `${item.title}（${item.eventType}）`,
    value: item.eventType,
  })),
);
const setOptions = computed(() =>
  setSource.value.map((item) => ({ label: `${item.name}（${item.scene}）`, value: item.id })),
);
const actionOptions = computed(() =>
  actionDefinitions.value.map((item) => ({
    label: `${item.title}${item.asyncOnly ? "（异步）" : ""}`,
    value: item.actionType,
  })),
);

function nextId() {
  return Date.now() + Math.floor(Math.random() * 1000);
}

function defaultCondition(): ConditionRow {
  const field = currentFields.value[0]?.name || "riskScore";
  return { field, id: nextId(), operator: ">=", value: "80" };
}

function resetConditionGroups() {
  rootLogic.value = "AND";
  conditionGroups.value = [
    { conditions: [defaultCondition()], id: nextId(), logic: "AND", name: "条件组 1" },
  ];
}

function getFieldType(fieldName: string) {
  return currentFields.value.find((field) => field.name === fieldName)?.type || "string";
}

function normalizeFieldType(type: string) {
  return type.trim().toLowerCase();
}

function isNumericType(type: string) {
  return ["decimal", "double", "float", "int", "integer", "long", "number"].includes(
    normalizeFieldType(type),
  );
}

function isBoolType(type: string) {
  return ["bool", "boolean"].includes(normalizeFieldType(type));
}

function isCollectionType(type: string) {
  return ["array", "json", "list", "map", "object"].includes(normalizeFieldType(type));
}

function formatScalarValue(raw: string, type: string) {
  const value = String(raw ?? "").trim();
  if (isNumericType(type)) {
    const numberValue = Number(value || 0);
    return Number.isFinite(numberValue) ? String(numberValue) : "0";
  }
  if (isBoolType(type)) return value === "true" || value === "1" ? "true" : "false";
  return JSON.stringify(value);
}

function formatListValue(condition: ConditionRow) {
  const type = getFieldType(condition.field);
  const values = condition.value
    .split(",")
    .map((item) => item.trim())
    .filter(Boolean)
    .map((item) => formatScalarValue(item, type));
  return `[${values.join(", ")}]`;
}

function formatRangeValues(condition: ConditionRow): [string, string] {
  const type = getFieldType(condition.field);
  const [start = "0", end = "0"] = condition.value.split(",").map((item) => item.trim());
  return [formatScalarValue(start, type), formatScalarValue(end, type)];
}

function formatLengthValue(condition: ConditionRow) {
  const numberValue = Number(condition.value || 0);
  return Number.isFinite(numberValue) ? String(numberValue) : "0";
}

function formatConditionValue(condition: ConditionRow) {
  return formatScalarValue(condition.value, getFieldType(condition.field));
}

function conditionToCel(condition: ConditionRow) {
  const field = condition.field;
  const value = formatConditionValue(condition);
  const type = getFieldType(field);
  switch (condition.operator) {
    case "between": {
      const [start, end] = formatRangeValues(condition);
      return `(${field} >= ${start} && ${field} <= ${end})`;
    }
    case "contains": {
      return isCollectionType(type)
        ? `${field}.exists(item, item == ${value})`
        : `${field}.contains(${value})`;
    }
    case "empty": {
      return isCollectionType(type) ? `size(${field}) == 0` : `${field} == ""`;
    }
    case "endsWith": {
      return `${field}.endsWith(${value})`;
    }
    case "in": {
      return `${field} in ${formatListValue(condition)}`;
    }
    case "ipInCidr": {
      return `ipInCidr(${field}, ${value})`;
    }
    case "lengthEq": {
      return `size(${field}) == ${formatLengthValue(condition)}`;
    }
    case "lengthGt": {
      return `size(${field}) > ${formatLengthValue(condition)}`;
    }
    case "lengthGte": {
      return `size(${field}) >= ${formatLengthValue(condition)}`;
    }
    case "lengthLt": {
      return `size(${field}) < ${formatLengthValue(condition)}`;
    }
    case "lengthLte": {
      return `size(${field}) <= ${formatLengthValue(condition)}`;
    }
    case "matches": {
      return `${field}.matches(${value})`;
    }
    case "notBetween": {
      const [start, end] = formatRangeValues(condition);
      return `(${field} < ${start} || ${field} > ${end})`;
    }
    case "notContains": {
      return isCollectionType(type)
        ? `!(${field}.exists(item, item == ${value}))`
        : `!(${field}.contains(${value}))`;
    }
    case "notEmpty": {
      return isCollectionType(type) ? `size(${field}) > 0` : `${field} != ""`;
    }
    case "notEndsWith": {
      return `!(${field}.endsWith(${value}))`;
    }
    case "notIn": {
      return `!(${field} in ${formatListValue(condition)})`;
    }
    case "notIpInCidr": {
      return `!ipInCidr(${field}, ${value})`;
    }
    case "notMatches": {
      return `!(${field}.matches(${value}))`;
    }
    case "notStartsWith": {
      return `!(${field}.startsWith(${value}))`;
    }
    case "startsWith": {
      return `${field}.startsWith(${value})`;
    }
    default: {
      return `${field} ${condition.operator} ${value}`;
    }
  }
}

function generateConditionExpression() {
  const groups = conditionGroups.value
    .map((group) => {
      const parts = group.conditions.map((condition) => conditionToCel(condition)).filter(Boolean);
      return parts.length > 1
        ? `(${parts.join(` ${group.logic === "AND" ? "&&" : "||"} `)})`
        : parts[0];
    })
    .filter(Boolean);
  formState.conditionExpression =
    groups.length > 0 ? groups.join(` ${rootLogic.value === "AND" ? "&&" : "||"} `) : "true";
  formState.conditionJson = {
    groups: conditionGroups.value,
    rootLogic: rootLogic.value,
    version: 1,
  };
}

function addGroup() {
  conditionGroups.value.push({
    conditions: [defaultCondition()],
    id: nextId(),
    logic: "AND",
    name: `条件组 ${conditionGroups.value.length + 1}`,
  });
  generateConditionExpression();
}

function removeGroup(groupId: number) {
  conditionGroups.value = conditionGroups.value.filter((group) => group.id !== groupId);
  if (conditionGroups.value.length === 0) resetConditionGroups();
  generateConditionExpression();
}

function addCondition(group: ConditionGroup) {
  group.conditions.push(defaultCondition());
  generateConditionExpression();
}

function removeCondition(group: ConditionGroup, conditionId: number) {
  group.conditions = group.conditions.filter((condition) => condition.id !== conditionId);
  if (group.conditions.length === 0) group.conditions.push(defaultCondition());
  generateConditionExpression();
}

function resetActionDrafts(actions: StrategyApi.ActionInput[] = []) {
  actionDrafts.value =
    actions.length > 0
      ? actions.map((action) => ({
          actionParamsText: JSON.stringify(action.actionParams ?? {}, null, 2),
          actionType: action.actionType,
          id: nextId(),
          sort: action.sort ?? 0,
          status: action.status ?? 1,
        }))
      : [
          {
            actionParamsText: '{\n  "reason": "命中风控策略"\n}',
            actionType: "security.alert",
            id: nextId(),
            sort: 0,
            status: 1,
          },
        ];
}

function addAction() {
  actionDrafts.value.push({
    actionParamsText: "{}",
    actionType: actionDefinitions.value[0]?.actionType || "security.alert",
    id: nextId(),
    sort: actionDrafts.value.length,
    status: 1,
  });
}

function removeAction(id: number) {
  actionDrafts.value = actionDrafts.value.filter((action) => action.id !== id);
}

function buildActions() {
  return actionDrafts.value.map((action) => ({
    actionParams: JSON.parse(action.actionParamsText || "{}") as Record<string, any>,
    actionType: action.actionType,
    sort: action.sort,
    status: action.status,
  }));
}

async function loadSets() {
  setLoading.value = true;
  try {
    const data = await getStrategySetListApi({
      keyword: setSearch.keyword || undefined,
      page: setPagination.current,
      pageSize: setPagination.pageSize,
      scene: setSearch.scene || undefined,
      status: setSearch.status,
    });
    setSource.value = data.items;
    setPagination.total = data.total;
  } finally {
    setLoading.value = false;
  }
}

async function loadRules() {
  loading.value = true;
  try {
    const data = await getStrategyListApi({
      eventType: searchForm.eventType || undefined,
      keyword: searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      setId: searchForm.setId,
      status: searchForm.status,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function resetForm() {
  Object.assign(formState, {
    actions: [],
    code: "",
    conditionExpression: "true",
    conditionJson: {},
    decision: "allow",
    decisionType: "sync",
    eventType: "security.request",
    id: undefined,
    name: "",
    priority: 0,
    remark: "",
    scope: "tenant",
    setId: setSource.value[0]?.id,
    status: 1,
    stopOnMatch: true,
  });
  resetConditionGroups();
  resetActionDrafts();
  generateConditionExpression();
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function restoreConditionJson(conditionJson?: Record<string, any>) {
  const groups = conditionJson?.groups as ConditionGroup[] | undefined;
  rootLogic.value = conditionJson?.rootLogic === "OR" ? "OR" : "AND";
  conditionGroups.value = Array.isArray(groups) && groups.length > 0 ? groups : [];
  if (conditionGroups.value.length === 0) resetConditionGroups();
}

function handleEdit(record: StrategyApi.Item) {
  Object.assign(formState, record);
  restoreConditionJson(record.conditionJson);
  resetActionDrafts(record.actions ?? []);
  editOpen.value = true;
}

async function handleSubmit() {
  generateConditionExpression();
  let actions: StrategyApi.ActionInput[];
  try {
    actions = buildActions();
  } catch {
    message.error("动作参数 JSON 格式不正确");
    return;
  }
  await editStrategyApi({ ...formState, actions });
  message.success("操作成功");
  editOpen.value = false;
  await loadRules();
}

function handleDelete(record: StrategyApi.Item) {
  Modal.confirm({
    content: `确定要删除策略"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteStrategyApi([record.id]);
      message.success("操作成功");
      await loadRules();
    },
  });
}

async function handleStatusChange(record: StrategyApi.Item, checked: boolean) {
  const status = checked ? 1 : 0;
  await setStrategyStatusApi(record.id, status);
  record.status = status;
  message.success("操作成功");
}

function resetSetForm() {
  Object.assign(setForm, {
    code: "",
    id: undefined,
    name: "",
    remark: "",
    scene: "risk",
    scope: "tenant",
    sort: 0,
    status: 1,
  });
}

function handleSetAdd() {
  resetSetForm();
  setEditOpen.value = true;
}

function handleSetEdit(record: StrategyApi.StrategySetItem) {
  Object.assign(setForm, record);
  setEditOpen.value = true;
}

async function handleSetSubmit() {
  await editStrategySetApi(setForm);
  message.success("操作成功");
  setEditOpen.value = false;
  await loadSets();
}

function handleSetDelete(record: StrategyApi.StrategySetItem) {
  Modal.confirm({
    content: `确定要删除策略集"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteStrategySetApi([record.id]);
      message.success("操作成功");
      await loadSets();
    },
  });
}

async function handleSetStatusChange(record: StrategyApi.StrategySetItem, checked: boolean) {
  const status = checked ? 1 : 0;
  await setStrategySetStatusApi(record.id, status);
  record.status = status;
  message.success("操作成功");
}

async function handleTest() {
  generateConditionExpression();
  let context: Record<string, any>;
  let actions: StrategyApi.ActionInput[];
  try {
    context = JSON.parse(testContext.value || "{}") as Record<string, any>;
    actions = buildActions();
  } catch {
    message.error("测试上下文或动作参数 JSON 格式不正确");
    return;
  }
  const result = await testStrategyApi({
    actions,
    conditionExpression: formState.conditionExpression,
    context,
    eventType: formState.eventType,
  });
  if (result.error) {
    message.error(result.error);
    return;
  }
  message.success(result.matched ? "策略命中" : "策略未命中");
}

function loadRuleSearch() {
  pagination.current = 1;
  loadRules();
}

function loadSetSearch() {
  setPagination.current = 1;
  loadSets();
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadRules();
}

function handleSetTableChange(pag: any) {
  setPagination.current = pag.current;
  setPagination.pageSize = pag.pageSize;
  loadSets();
}

onMounted(async () => {
  [eventSchemas.value, actionDefinitions.value] = await Promise.all([
    getDataIntegrationFieldTemplateListApi(),
    getStrategyActionListApi(),
  ]);
  resetConditionGroups();
  resetActionDrafts();
  await Promise.all([loadSets(), loadRules()]);
});
</script>

<template>
  <div class="p-4">
    <a-tabs v-model:active-key="activeTab">
      <a-tab-pane key="sets" tab="策略集">
        <a-card>
          <div class="mb-4 flex items-center justify-between">
            <a-form layout="inline">
              <a-form-item label="关键字">
                <a-input v-model:value="setSearch.keyword" allow-clear placeholder="名称/编码" />
              </a-form-item>
              <a-form-item label="场景">
                <a-select v-model:value="setSearch.scene" :style="{ width: '140px' }" allow-clear>
                  <a-select-option value="risk">风控</a-select-option>
                  <a-select-option value="security">安全</a-select-option>
                  <a-select-option value="marketing">营销</a-select-option>
                  <a-select-option value="automation">自动化</a-select-option>
                </a-select>
              </a-form-item>
              <a-form-item>
                <a-button type="primary" @click="loadSetSearch">搜索</a-button>
              </a-form-item>
            </a-form>
            <a-button type="primary" @click="handleSetAdd">新增策略集</a-button>
          </div>
          <a-table
            :columns="setColumns"
            :data-source="setSource"
            :loading="setLoading"
            :pagination="{
              current: setPagination.current,
              pageSize: setPagination.pageSize,
              total: setPagination.total,
              showSizeChanger: true,
            }"
            row-key="id"
            @change="handleSetTableChange"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'status'">
                <a-switch
                  :checked="record.status === 1"
                  @change="(checked: boolean) => handleSetStatusChange(record, checked)"
                />
              </template>
              <template v-if="column.key === 'action'">
                <a-button size="small" type="link" @click="handleSetEdit(record)">编辑</a-button>
                <a-button danger size="small" type="link" @click="handleSetDelete(record)">
                  删除
                </a-button>
              </template>
            </template>
          </a-table>
        </a-card>
      </a-tab-pane>

      <a-tab-pane key="rules" tab="策略管理">
        <a-card>
          <a-form class="mb-4" layout="inline">
            <a-form-item label="策略集">
              <a-select
                v-model:value="searchForm.setId"
                :options="setOptions"
                :style="{ width: '220px' }"
                allow-clear
                placeholder="全部策略集"
              />
            </a-form-item>
            <a-form-item label="事件模型">
              <a-select
                v-model:value="searchForm.eventType"
                :options="eventOptions"
                :style="{ width: '220px' }"
                allow-clear
                placeholder="全部事件模型"
              />
            </a-form-item>
            <a-form-item label="关键字">
              <a-input v-model:value="searchForm.keyword" allow-clear placeholder="策略名称/编码" />
            </a-form-item>
            <a-form-item>
              <a-button type="primary" @click="loadRuleSearch">搜索</a-button>
            </a-form-item>
            <a-form-item>
              <a-button type="primary" @click="handleAdd">新增策略</a-button>
            </a-form-item>
          </a-form>
          <a-table
            v-model:selected-row-keys="selectedRowKeys"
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
              <template v-if="column.dataIndex === 'decision'">
                <a-tag
                  :color="
                    record.decision === 'deny'
                      ? 'red'
                      : record.decision === 'challenge'
                        ? 'orange'
                        : 'blue'
                  "
                >
                  {{ record.decision }}
                </a-tag>
              </template>
              <template v-if="column.dataIndex === 'status'">
                <a-switch
                  :checked="record.status === 1"
                  @change="(checked: boolean) => handleStatusChange(record, checked)"
                />
              </template>
              <template v-if="column.key === 'action'">
                <a-button size="small" type="link" @click="handleEdit(record)">编辑</a-button>
                <a-button danger size="small" type="link" @click="handleDelete(record)">
                  删除
                </a-button>
              </template>
            </template>
          </a-table>
        </a-card>
      </a-tab-pane>
    </a-tabs>

    <a-modal v-model:open="setEditOpen" title="策略集配置" width="640px" @ok="handleSetSubmit">
      <a-form :label-col="{ span: 5 }" :model="setForm">
        <a-form-item label="名称" required><a-input v-model:value="setForm.name" /></a-form-item>
        <a-form-item label="编码" required><a-input v-model:value="setForm.code" /></a-form-item>
        <a-form-item label="场景">
          <a-select v-model:value="setForm.scene">
            <a-select-option value="risk">风控</a-select-option>
            <a-select-option value="security">安全</a-select-option>
            <a-select-option value="marketing">营销</a-select-option>
            <a-select-option value="automation">自动化</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="作用域">
          <a-radio-group v-model:value="setForm.scope">
            <a-radio value="tenant">当前租户</a-radio>
            <a-radio value="platform">平台全局</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="setForm.remark" :auto-size="{ minRows: 2, maxRows: 4 }" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal v-model:open="editOpen" title="风控策略配置" width="1280px" @ok="handleSubmit">
      <a-form class="rule-editor-form" :model="formState" layout="vertical">
        <div class="rule-editor-sections">
          <section class="rule-editor-section basic-section">
            <div class="rule-section-header">
              <span class="rule-section-index">1</span>
              <div>
                <div class="rule-section-title">基础信息</div>
                <div class="rule-section-desc">策略归属、事件模型与执行策略。</div>
              </div>
            </div>
            <a-row class="rule-basic-grid" :gutter="[16, 8]">
              <a-col :span="8">
                <a-form-item label="策略名称" required>
                  <a-input v-model:value="formState.name" />
                </a-form-item>
              </a-col>
              <a-col :span="8">
                <a-form-item label="策略编码">
                  <a-input v-model:value="formState.code" />
                </a-form-item>
              </a-col>
              <a-col :span="8">
                <a-form-item label="策略集">
                  <a-select v-model:value="formState.setId" :options="setOptions" allow-clear />
                </a-form-item>
              </a-col>
              <a-col :span="8">
                <a-form-item label="事件模型" required>
                  <a-select v-model:value="formState.eventType" :options="eventOptions" />
                </a-form-item>
              </a-col>
              <a-col :span="8">
                <a-form-item label="决策">
                  <a-select v-model:value="formState.decision">
                    <a-select-option value="allow">allow</a-select-option
                    ><a-select-option value="deny">deny</a-select-option
                    ><a-select-option value="review">review</a-select-option
                    ><a-select-option value="challenge">challenge</a-select-option>
                  </a-select>
                </a-form-item>
              </a-col>
              <a-col :span="8">
                <a-form-item label="优先级">
                  <a-input-number v-model:value="formState.priority" class="w-full" />
                </a-form-item>
              </a-col>
            </a-row>
          </section>

          <section class="rule-editor-section condition-section">
            <div class="rule-section-header">
              <span class="rule-section-index">2</span>
              <div>
                <div class="rule-section-title">条件编辑器</div>
                <div class="rule-section-desc">字段条件与 CEL 表达式。</div>
              </div>
            </div>
            <div class="condition-toolbar">
              <span>组间关系</span>
              <a-radio-group
                v-model:value="rootLogic"
                button-style="solid"
                class="logic-toggle"
                @change="generateConditionExpression"
              >
                <a-radio-button value="AND">AND</a-radio-button>
                <a-radio-button value="OR">OR</a-radio-button>
              </a-radio-group>
              <a-button class="rule-add-group" ghost type="primary" @click="addGroup">
                新增条件组
              </a-button>
              <a-button type="primary" @click="generateConditionExpression">生成 CEL</a-button>
            </div>
            <div class="rule-condition-groups">
              <div v-for="group in conditionGroups" :key="group.id" class="condition-group">
                <div class="condition-group-header">
                  <div class="condition-group-title">
                    <a-input v-model:value="group.name" class="group-name-input" />
                    <a-radio-group
                      v-model:value="group.logic"
                      button-style="solid"
                      class="logic-toggle"
                      @change="generateConditionExpression"
                    >
                      <a-radio-button value="AND">AND</a-radio-button>
                      <a-radio-button value="OR">OR</a-radio-button>
                    </a-radio-group>
                  </div>
                  <div class="condition-group-actions">
                    <a-button
                      class="rule-add-condition"
                      size="small"
                      type="primary"
                      @click="addCondition(group)"
                    >
                      添加条件
                    </a-button>
                    <a-button danger size="small" type="link" @click="removeGroup(group.id)">
                      删除组
                    </a-button>
                  </div>
                </div>
                <div
                  v-for="condition in group.conditions"
                  :key="condition.id"
                  class="condition-row"
                >
                  <a-select
                    v-model:value="condition.field"
                    :options="
                      currentFields.map((field) => ({
                        label: `${field.title}（${field.name}）`,
                        value: field.name,
                      }))
                    "
                    @change="generateConditionExpression"
                  />
                  <a-select
                    v-model:value="condition.operator"
                    :options="operatorOptions"
                    @change="generateConditionExpression"
                  />
                  <a-input
                    v-model:value="condition.value"
                    placeholder="条件值，列表/区间用英文逗号分隔"
                    @change="generateConditionExpression"
                  />
                  <a-button danger type="link" @click="removeCondition(group, condition.id)">
                    删除
                  </a-button>
                </div>
              </div>
            </div>
            <a-form-item class="rule-full-item" label="CEL" required>
              <a-textarea
                v-model:value="formState.conditionExpression"
                :auto-size="{ minRows: 3, maxRows: 6 }"
              />
            </a-form-item>
          </section>

          <section class="rule-editor-section action-section">
            <div class="rule-section-header">
              <span class="rule-section-index">3</span>
              <div>
                <div class="rule-section-title">动作编排</div>
                <div class="rule-section-desc">命中后的授权动作队列。</div>
              </div>
            </div>
            <div class="rule-actions">
              <div v-for="action in actionDrafts" :key="action.id" class="action-row">
                <a-select
                  v-model:value="action.actionType"
                  :options="actionOptions"
                  class="action-type"
                  show-search
                />
                <a-input-number v-model:value="action.sort" class="action-sort" />
                <a-switch
                  class="action-enabled"
                  :checked="action.status === 1"
                  @change="(checked: boolean) => (action.status = checked ? 1 : 0)"
                />
                <a-textarea
                  v-model:value="action.actionParamsText"
                  :auto-size="{ minRows: 2, maxRows: 5 }"
                  class="action-params"
                />
                <a-button danger class="action-remove" type="link" @click="removeAction(action.id)">
                  删除
                </a-button>
              </div>
              <a-button class="rule-add-action" type="primary" @click="addAction">
                添加动作
              </a-button>
            </div>
          </section>

          <section class="rule-editor-section test-section">
            <div class="rule-section-header">
              <span class="rule-section-index">4</span>
              <div>
                <div class="rule-section-title">测试运行</div>
                <div class="rule-section-desc">上下文样例与命中结果。</div>
              </div>
            </div>
            <a-form-item class="rule-full-item" label="上下文 JSON">
              <a-textarea v-model:value="testContext" :auto-size="{ minRows: 3, maxRows: 6 }" />
              <a-button class="mt-2" @click="handleTest">测试当前策略</a-button>
            </a-form-item>
            <a-form-item class="rule-full-item" label="备注">
              <a-textarea
                v-model:value="formState.remark"
                :auto-size="{ minRows: 2, maxRows: 4 }"
              />
            </a-form-item>
          </section>
        </div>
      </a-form>
    </a-modal>
  </div>
</template>

<style scoped>
.rule-editor-form {
  padding-top: 4px;
}

.rule-editor-sections {
  display: grid;
  gap: 16px;
}

.rule-editor-section {
  padding: 16px;
  background: hsl(var(--background));
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}

.rule-section-header {
  display: flex;
  gap: 12px;
  align-items: flex-start;
  padding-bottom: 12px;
  margin-bottom: 16px;
  border-bottom: 1px solid hsl(var(--border));
}

.rule-section-index {
  display: inline-flex;
  flex: 0 0 28px;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  font-size: 14px;
  font-weight: 600;
  line-height: 1;
  color: #fff;
  background: #1677ff;
  border-radius: 999px;
}

.action-section .rule-section-index {
  background: #13a8a8;
}

.test-section .rule-section-index {
  background: #faad14;
}

.rule-section-title {
  font-size: 15px;
  font-weight: 600;
  line-height: 1.4;
  color: hsl(var(--foreground));
}

.rule-section-desc {
  margin-top: 2px;
  font-size: 12px;
  line-height: 1.6;
  color: hsl(var(--muted-foreground));
}

.rule-basic-grid {
  margin-bottom: -12px;
}

.rule-condition-groups {
  display: grid;
  gap: 12px;
}

.condition-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: center;
  margin-bottom: 12px;
}

.rule-add-group,
.rule-add-condition,
.rule-add-action {
  font-weight: 600;
  box-shadow: 0 6px 14px rgb(22 119 255 / 14%);
}

.rule-add-condition {
  min-width: 88px;
}

.condition-group {
  padding: 12px;
  background: hsl(var(--muted) / 35%);
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}

.condition-group-header {
  display: grid;
  grid-template-columns: minmax(420px, 1fr) auto;
  gap: 12px;
  align-items: center;
  margin-bottom: 12px;
}

.condition-group-title {
  display: flex;
  gap: 12px;
  align-items: center;
  min-width: 0;
}

.group-name-input {
  flex: 0 0 220px;
  width: 220px;
}

.condition-group-actions {
  display: flex;
  gap: 8px;
  justify-content: flex-end;
  white-space: nowrap;
}

.logic-toggle {
  flex: 0 0 auto;
  white-space: nowrap;
}

.logic-toggle :deep(.ant-radio-button-wrapper) {
  min-width: 64px;
  text-align: center;
}

.condition-row,
.action-row {
  display: grid;
  grid-template-columns: minmax(280px, 1fr) 160px minmax(280px, 1.4fr) 56px;
  gap: 12px;
  align-items: center;
  margin-bottom: 10px;
}

.action-row {
  grid-template-columns: minmax(260px, 0.9fr) 96px 88px minmax(360px, 1.6fr) 56px;
}

.rule-actions {
  display: grid;
  gap: 10px;
}

.condition-row > *,
.action-row > * {
  min-width: 0;
}

.action-type,
.action-params,
.action-sort {
  width: 100%;
}

.action-enabled,
.action-remove {
  justify-self: center;
}

.rule-add-action {
  width: 100%;
  height: 38px;
  border-radius: 6px;
}

.rule-full-item {
  margin-top: 12px;
}

.rule-editor-section :deep(.ant-form-item:last-child) {
  margin-bottom: 0;
}

@media (width <= 960px) {
  .condition-group-header,
  .condition-row,
  .action-row {
    grid-template-columns: 1fr;
  }

  .condition-group-actions {
    justify-content: flex-start;
  }
}
</style>
