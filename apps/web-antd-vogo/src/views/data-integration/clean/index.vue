<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  type DataIntegrationApi,
  deleteDataIntegrationCleanTaskApi,
  editDataIntegrationCleanTaskApi,
  getDataIntegrationCleanTaskFieldListApi,
  getDataIntegrationCleanTaskListApi,
  getDataIntegrationFieldTemplateListApi,
  getDataIntegrationSinkListApi,
  getDataIntegrationSourceListApi,
  sampleDataIntegrationCleanTaskApi,
  setDataIntegrationCleanTaskStatusApi,
  testDataIntegrationCleanTaskApi,
} from "#/api/data-integration/data-integration";

defineOptions({ name: "DataIntegrationClean" });

interface DispatchTargetForm {
  config: Record<string, any>;
  enabled: boolean;
  sinkCode?: string;
  type: "sink" | "strategy_engine";
}

interface CleanFieldForm {
  actions: string[];
  defaultValue?: string;
  enabled: boolean;
  maskMode?: string;
  name: string;
  pattern?: string;
  replacement?: string;
  sampleValues?: string[];
  setValue?: string;
  target?: string;
  title?: string;
  totalCount?: number;
  type: string;
}

interface FilterConditionForm {
  field: string;
  operator: string;
  value?: string;
  valueTo?: string;
}

interface FilterGroupForm {
  conditions: FilterConditionForm[];
  logic: "and" | "or";
}

const sourceTypes = [
  { label: "Kafka", value: "kafka" },
  { label: "S3", value: "s3" },
  { label: "日志", value: "log" },
  { label: "HTTP", value: "http" },
  { label: "手动", value: "manual" },
];

const taskTemplates: Record<string, Record<string, any>> = {
  http: { payloadFormat: "json", rateLimit: 100, sampleRatio: 100, token: "" },
  kafka: {
    groupId: "",
    maxBytes: 5_242_880,
    maxWaitSeconds: 5,
    minBytes: 1,
    payloadFormat: "json",
    sampleLimit: 50,
    sampleMode: "earliest",
    sampleRatio: 100,
    sampleTimeoutSeconds: 10,
    startMode: "latest",
    startOffset: 0,
    textDelimiter: "whitespace",
    textHeader: "",
    topic: "risk-events",
  },
  log: {
    maxBytes: 5_242_880,
    path: "./logs/security-events.jsonl",
    payloadFormat: "json",
    sampleRatio: 100,
    textDelimiter: "whitespace",
    textHeader: "",
  },
  manual: {},
  s3: {
    bucket: "logs",
    maxObjects: 100,
    payloadFormat: "json",
    prefix: "events/",
    sampleRatio: 100,
    textDelimiter: "whitespace",
    textHeader: "",
  },
};

const fieldCleanActionOptions = [
  { label: "去除空格", value: "trim" },
  { label: "转字符串", value: "to_string" },
  { label: "转整数", value: "to_int" },
  { label: "转小数", value: "to_float" },
  { label: "转布尔", value: "to_bool" },
  { label: "解析 JSON", value: "parse_json" },
  { label: "字段脱敏", value: "mask" },
  { label: "默认值", value: "default" },
  { label: "设置字段", value: "set_field" },
  { label: "重命名字段", value: "rename" },
  { label: "正则替换", value: "regex_replace" },
  { label: "删除字段", value: "remove" },
];

const fieldTypeOptions = [
  { label: "字符串", value: "string" },
  { label: "整数", value: "int" },
  { label: "数字", value: "number" },
  { label: "小数", value: "float" },
  { label: "布尔", value: "boolean" },
  { label: "对象", value: "object" },
  { label: "数组", value: "array" },
];

const filterLogicOptions = [
  { label: "AND", value: "and" },
  { label: "OR", value: "or" },
];

const filterOperatorOptions = [
  { label: "等于", value: "eq" },
  { label: "不等于", value: "ne" },
  { label: "包含", value: "contains" },
  { label: "不包含", value: "not_contains" },
  { label: "正则匹配", value: "matches" },
  { label: "为空", value: "empty" },
  { label: "不为空", value: "not_empty" },
  { label: "大于", value: "gt" },
  { label: "大于等于", value: "gte" },
  { label: "小于", value: "lt" },
  { label: "小于等于", value: "lte" },
  { label: "区间", value: "between" },
  { label: "在列表中", value: "in" },
  { label: "不在列表中", value: "not_in" },
];

const cleanErrorPolicies = [
  { label: "跳过异常数据", value: "skip" },
  { label: "保留原始数据", value: "keep_raw" },
  { label: "停止当前任务", value: "stop_task" },
];

const payloadFormatOptions = [
  { label: "JSON / JSON Lines", value: "json" },
  { label: "文本表头", value: "text" },
];

const textDelimiterOptions = [
  { label: "空白分隔", value: "whitespace" },
  { label: "逗号", value: "comma" },
  { label: "Tab", value: "tab" },
  { label: "竖线", value: "pipe" },
];

const kafkaStartModeOptions = [
  { label: "最新数据", value: "latest" },
  { label: "最老数据", value: "earliest" },
  { label: "指定位点", value: "specific" },
];

const kafkaSampleModeOptions = [
  { label: "从历史数据采样", value: "earliest" },
  { label: "从最新数据采样", value: "latest" },
  { label: "从指定位点采样", value: "specific" },
];

const dispatchTargetTypes = [
  { label: "策略引擎", value: "strategy_engine" },
  { label: "输出目标", value: "sink" },
];

const editorStepItems = [
  { description: "配置数据源", title: "集成" },
  { description: "选择字段模板并配置清洗动作", title: "清洗" },
  { description: "配置策略引擎或下游输出", title: "输出" },
];

const loading = ref(false);
const bulkLoading = ref(false);
const samplingFields = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<DataIntegrationApi.CleanTaskItem[]>([]);
const fieldTemplates = ref<DataIntegrationApi.FieldTemplateItem[]>([]);
const sinks = ref<DataIntegrationApi.SinkItem[]>([]);
const sources = ref<DataIntegrationApi.DataSourceItem[]>([]);
const selectedRowKeys = ref<string[]>([]);
const currentEditorStep = ref(0);
const selectedFieldTemplate = ref<string>();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({
  broker: "",
  bucket: "",
  groupId: "",
  keyword: "",
  path: "",
  prefix: "",
  sourceId: undefined as string | undefined,
  sourceType: undefined as string | undefined,
  status: undefined as number | undefined,
  topic: "",
  username: "",
});
const form = reactive<DataIntegrationApi.CleanTaskEditParams>({
  code: "",
  config: taskTemplates.kafka,
  name: "",
  sourceId: "",
  status: 1,
});
const configForm = reactive({
  bucket: "logs",
  groupId: "",
  maxBytes: 5_242_880,
  maxObjects: 100,
  maxWaitSeconds: 5,
  minBytes: 1,
  path: "./logs/security-events.jsonl",
  payloadFormat: "json",
  prefix: "events/",
  rateLimit: 100,
  sampleLimit: 50,
  sampleMode: "earliest",
  sampleRatio: 100,
  sampleTimeoutSeconds: 10,
  startMode: "latest",
  startOffset: 0,
  textDelimiter: "whitespace",
  textHeader: "",
  token: "",
  topic: "risk-events",
});
const cleanErrorPolicy = ref("skip");
const cleanExtraSteps = ref<Record<string, any>[]>([]);
const fieldCleanRows = ref<CleanFieldForm[]>([]);
const agentFieldSyncing = ref(false);
const agentFieldTotal = ref(0);
const agentFieldLastSyncedAt = ref("");
const parseDepth = ref<number | undefined>();
const filterEnabled = ref(false);
const filterLogic = ref<"and" | "or">("and");
const filterGroups = ref<FilterGroupForm[]>([]);
const dispatchFailurePolicy = ref("continue");
const dispatchMode = ref("parallel");
const dispatchTargets = ref<DispatchTargetForm[]>([
  { config: {}, enabled: true, type: "strategy_engine" },
]);

const sourceOptions = computed(() =>
  sources.value
    .filter((item) => item.status === 1)
    .map((item) => ({
      label: `${item.name}（${item.code} / ${item.sourceType}）`,
      value: item.id,
    })),
);
const sourceFilterOptions = computed(() =>
  sources.value.map((item) => ({
    label: `${item.name}（${item.code} / ${item.sourceType}）`,
    value: item.id,
  })),
);
const sinkOptions = computed(() =>
  sinks.value
    .filter((item) => item.status === 1)
    .map((item) => ({
      label: `${item.name}（${item.code} / ${item.sinkType}）`,
      value: item.code,
    })),
);
const eventSchemaOptions = computed(() =>
  fieldTemplates.value
    .filter((item) => item.status === 1)
    .map((item) => ({
      label: `${item.title}（${item.eventType}）`,
      value: item.eventType,
    })),
);
const cleanFieldOptions = computed(() =>
  fieldCleanRows.value
    .filter((field) => field.name)
    .map((field) => ({
      label: field.name,
      value: field.name,
    })),
);
const fieldSourceSummary = computed(() => {
  const total = fieldCleanRows.value.length;
  if (agentFieldTotal.value > 0) {
    return `当前展示 ${total} 个合并字段，包含 Agent 已采集字段 ${agentFieldTotal.value} 个`;
  }
  return `当前展示 ${total} 个字段`;
});

const selectedSourceType = computed(
  () => sources.value.find((item) => item.id === form.sourceId)?.sourceType ?? "kafka",
);
const selectedCount = computed(() => selectedRowKeys.value.length);
const hasRows = computed(() => pagination.total > 0);
const rowSelection = computed(() => ({
  onChange: (keys: Array<number | string>) => {
    selectedRowKeys.value = keys.map(String);
  },
  preserveSelectedRowKeys: true,
  selectedRowKeys: selectedRowKeys.value,
}));

const columns = [
  { dataIndex: "name", title: "集成名称" },
  { dataIndex: "code", title: "编码", width: 150 },
  { dataIndex: "sourceCode", title: "数据源", width: 150 },
  { dataIndex: "sourceType", title: "类型", width: 100 },
  { dataIndex: "status", title: "状态", width: 90 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 220 },
];

function normalizedTaskSlug() {
  return (
    String(form.code || form.name || "task")
      .trim()
      .toLowerCase()
      .replaceAll(/[^a-z0-9_-]+/g, "-")
      .replaceAll(/^-+|-+$/g, "") || "task"
  );
}

function defaultKafkaGroupId() {
  return `vogo-rule-${normalizedTaskSlug()}`;
}

function resetConfig(sourceType: string, config: Record<string, any> = {}) {
  const template = taskTemplates[sourceType] ?? {};
  Object.assign(configForm, {
    bucket: config.bucket ?? template.bucket ?? "logs",
    groupId: config.groupId ?? template.groupId ?? "",
    maxBytes: config.maxBytes ?? template.maxBytes ?? 5_242_880,
    maxObjects: config.maxObjects ?? template.maxObjects ?? 100,
    maxWaitSeconds: config.maxWaitSeconds ?? template.maxWaitSeconds ?? 5,
    minBytes: config.minBytes ?? template.minBytes ?? 1,
    path: config.path ?? template.path ?? "./logs/security-events.jsonl",
    payloadFormat: config.payloadFormat ?? template.payloadFormat ?? "json",
    prefix: config.prefix ?? template.prefix ?? "events/",
    rateLimit: config.rateLimit ?? template.rateLimit ?? 100,
    sampleLimit: config.sampleLimit ?? template.sampleLimit ?? 50,
    sampleMode: config.sampleMode ?? template.sampleMode ?? "earliest",
    sampleRatio: config.sampleRatio ?? template.sampleRatio ?? 100,
    sampleTimeoutSeconds: config.sampleTimeoutSeconds ?? template.sampleTimeoutSeconds ?? 10,
    startMode: config.startMode ?? template.startMode ?? "latest",
    startOffset: config.startOffset ?? template.startOffset ?? 0,
    textDelimiter: config.textDelimiter ?? template.textDelimiter ?? "whitespace",
    textHeader: config.textHeader ?? template.textHeader ?? "",
    token: config.token ?? template.token ?? "",
    topic: config.topic ?? template.topic ?? "risk-events",
  });
}

function buildPayloadParserConfig() {
  return {
    payloadFormat: configForm.payloadFormat,
    textDelimiter: configForm.payloadFormat === "text" ? configForm.textDelimiter : undefined,
    textHeader: configForm.payloadFormat === "text" ? configForm.textHeader : undefined,
  };
}

function buildConfig() {
  const parserConfig = buildPayloadParserConfig();
  if (selectedSourceType.value === "kafka") {
    return {
      groupId: configForm.groupId || defaultKafkaGroupId(),
      maxBytes: configForm.maxBytes,
      maxWaitSeconds: configForm.maxWaitSeconds,
      minBytes: configForm.minBytes,
      ...parserConfig,
      sampleLimit: configForm.sampleLimit,
      sampleMode: configForm.sampleMode,
      sampleRatio: configForm.sampleRatio,
      sampleTimeoutSeconds: configForm.sampleTimeoutSeconds,
      startMode: configForm.startMode,
      startOffset: configForm.startMode === "specific" ? configForm.startOffset : undefined,
      topic: configForm.topic,
    };
  }
  if (selectedSourceType.value === "s3") {
    return {
      bucket: configForm.bucket,
      maxObjects: configForm.maxObjects,
      ...parserConfig,
      prefix: configForm.prefix,
      sampleRatio: configForm.sampleRatio,
    };
  }
  if (selectedSourceType.value === "log") {
    return {
      maxBytes: configForm.maxBytes,
      path: configForm.path,
      ...parserConfig,
      sampleRatio: configForm.sampleRatio,
    };
  }
  if (selectedSourceType.value === "http") {
    return {
      rateLimit: configForm.rateLimit,
      sampleRatio: configForm.sampleRatio,
      token: configForm.token,
      ...parserConfig,
    };
  }
  return { sampleRatio: configForm.sampleRatio };
}

function createCleanField(name = "", type = "string", title = ""): CleanFieldForm {
  return {
    actions: [],
    defaultValue: "",
    enabled: false,
    maskMode: "redact",
    name,
    pattern: "",
    replacement: "",
    sampleValues: [],
    setValue: "",
    target: "",
    title,
    totalCount: 0,
    type,
  };
}

function defaultCleanFields() {
  return [];
}

function mergeFieldAction(
  row: CleanFieldForm,
  action: string,
  patch: Partial<CleanFieldForm> = {},
) {
  row.enabled = true;
  if (!row.actions.includes(action)) row.actions.push(action);
  Object.assign(row, patch);
}

function inferCleanFieldsFromSteps(steps: Record<string, any>[]) {
  const rows = new Map<string, CleanFieldForm>();
  const getRow = (field: string) => {
    if (!rows.has(field)) rows.set(field, createCleanField(field));
    return rows.get(field)!;
  };
  cleanExtraSteps.value = [];
  for (const step of steps) {
    const type = String(step.type ?? "");
    const field = String(step.field ?? step.path ?? step.from ?? "");
    if (!field || type === "drop_if" || type === "set_event_type") {
      cleanExtraSteps.value.push(step);
      continue;
    }
    const row = getRow(field);
    switch (type) {
      case "default": {
        mergeFieldAction(row, "default", { defaultValue: step.value ?? "" });

        break;
      }
      case "mask": {
        mergeFieldAction(row, "mask", { maskMode: step.mode ?? "redact" });

        break;
      }
      case "regex_replace": {
        mergeFieldAction(row, "regex_replace", {
          pattern: step.pattern ?? "",
          replacement: step.replacement ?? "",
        });

        break;
      }
      case "rename": {
        mergeFieldAction(row, "rename", { target: step.to ?? "" });

        break;
      }
      case "set_field": {
        mergeFieldAction(row, "set_field", { setValue: step.value ?? "" });

        break;
      }
      default: {
        mergeFieldAction(row, type);
      }
    }
  }
  return [...rows.values()];
}

function normalizeCleanFields(config: Record<string, any> = {}) {
  normalizeFilterConfig(config.filter ?? {});
  parseDepth.value =
    Number(config.parseDepth ?? 0) > 0 ? Number(config.parseDepth ?? 0) : undefined;
  const steps = Array.isArray(config.steps) ? config.steps : [];
  const fields = Array.isArray(config.fields) ? config.fields : [];
  if (fields.length > 0) {
    fieldCleanRows.value = fields.map((item: Record<string, any>) => ({
      ...createCleanField(
        String(item.name ?? ""),
        String(item.type ?? "string"),
        String(item.title ?? ""),
      ),
      actions: Array.isArray(item.actions) ? item.actions.map(String) : [],
      defaultValue: item.defaultValue ?? "",
      enabled: item.enabled === true,
      maskMode: item.maskMode ?? "redact",
      pattern: item.pattern ?? "",
      replacement: item.replacement ?? "",
      sampleValues: Array.isArray(item.sampleValues) ? item.sampleValues.map(String) : [],
      setValue: item.setValue ?? "",
      target: item.target ?? "",
      totalCount: Number(item.totalCount ?? 0),
    }));
    cleanExtraSteps.value = steps.filter((step: Record<string, any>) =>
      ["drop_if", "set_event_type"].includes(String(step.type ?? "")),
    );
    return;
  }
  const inferred = inferCleanFieldsFromSteps(steps);
  fieldCleanRows.value = inferred.length > 0 ? inferred : defaultCleanFields();
}

function normalizeDispatchConfig(config: Record<string, any> = {}) {
  const targets = Array.isArray(config.targets) ? config.targets : [];
  dispatchMode.value = config.mode ?? "parallel";
  dispatchFailurePolicy.value = config.failurePolicy ?? "continue";
  dispatchTargets.value =
    targets.length > 0
      ? targets.map((item: Record<string, any>) => ({
          config: item.config ?? {},
          enabled: item.enabled !== false,
          sinkCode: item.sinkCode ?? "",
          type: item.type === "sink" ? "sink" : "strategy_engine",
        }))
      : [{ config: {}, enabled: true, type: "strategy_engine" }];
}

function buildCleanConfig() {
  return {
    filter: buildFilterConfig(),
    fields: fieldCleanRows.value.map((field) => ({ ...field })),
    parseDepth: Number(parseDepth.value ?? 0),
    steps: [...buildFieldCleanSteps(), ...cleanExtraSteps.value],
  };
}

function createFilterCondition(): FilterConditionForm {
  return {
    field: fieldCleanRows.value[0]?.name ?? "payload",
    operator: "eq",
    value: "",
    valueTo: "",
  };
}

function createFilterGroup(conditions: FilterConditionForm[] = [createFilterCondition()]) {
  return { conditions, logic: "and" as const };
}

function defaultFilterGroups() {
  return [createFilterGroup()];
}

function normalizeFilterConfig(filter: Record<string, any> = {}) {
  filterEnabled.value = filter.enabled === true;
  filterLogic.value = filter.logic === "or" ? "or" : "and";
  const groups = Array.isArray(filter.groups) ? filter.groups : [];
  filterGroups.value =
    groups.length > 0
      ? groups.map((group: Record<string, any>) => ({
          conditions: Array.isArray(group.conditions)
            ? group.conditions.map((condition: Record<string, any>) => ({
                field: String(condition.field ?? ""),
                operator: String(condition.operator ?? "eq"),
                value: Array.isArray(condition.value)
                  ? String(condition.value[0] ?? "")
                  : String(condition.value ?? ""),
                valueTo: Array.isArray(condition.value)
                  ? String(condition.value[1] ?? "")
                  : String(condition.max ?? ""),
              }))
            : [createFilterCondition()],
          logic: group.logic === "or" ? "or" : "and",
        }))
      : defaultFilterGroups();
}

function buildFilterConfig() {
  return {
    enabled: filterEnabled.value,
    groups: filterGroups.value.map((group) => ({
      conditions: group.conditions
        .filter((condition) => condition.field && condition.operator)
        .map((condition) => ({
          field: condition.field,
          operator: condition.operator,
          value:
            condition.operator === "between"
              ? [condition.value ?? "", condition.valueTo ?? ""]
              : (condition.value ?? ""),
        })),
      logic: group.logic,
    })),
    logic: filterLogic.value,
  };
}

function hasActiveFilterConfig() {
  return (
    filterEnabled.value &&
    filterGroups.value.some((group) =>
      group.conditions.some((condition) => condition.field && condition.operator),
    )
  );
}

function hasActiveCleanConfig() {
  return (
    hasActiveFilterConfig() ||
    cleanExtraSteps.value.length > 0 ||
    fieldCleanRows.value.some((field) => field.enabled && field.name && field.actions.length > 0)
  );
}

function addFilterGroup() {
  filterGroups.value.push(createFilterGroup());
}

function removeFilterGroup(index: number) {
  filterGroups.value.splice(index, 1);
  if (filterGroups.value.length === 0) filterGroups.value = defaultFilterGroups();
}

function addFilterCondition(group: FilterGroupForm) {
  group.conditions.push(createFilterCondition());
}

function removeFilterCondition(group: FilterGroupForm, index: number) {
  group.conditions.splice(index, 1);
  if (group.conditions.length === 0) group.conditions.push(createFilterCondition());
}

function buildFieldCleanSteps() {
  const steps: Record<string, any>[] = [];
  for (const field of fieldCleanRows.value) {
    if (!field.enabled || !field.name) continue;
    for (const action of field.actions) {
      switch (action) {
        case "default": {
          steps.push({ field: field.name, type: "default", value: field.defaultValue ?? "" });

          break;
        }
        case "mask": {
          steps.push({ field: field.name, mode: field.maskMode ?? "redact", type: "mask" });

          break;
        }
        case "regex_replace": {
          steps.push({
            field: field.name,
            pattern: field.pattern ?? "",
            replacement: field.replacement ?? "",
            type: "regex_replace",
          });

          break;
        }
        case "rename": {
          if (field.target) steps.push({ from: field.name, to: field.target, type: "rename" });

          break;
        }
        case "set_field": {
          steps.push({ field: field.name, type: "set_field", value: field.setValue ?? "" });

          break;
        }
        default: {
          steps.push({ field: field.name, type: action });
        }
      }
    }
  }
  return steps;
}

function buildDispatchConfig() {
  return {
    failurePolicy: dispatchFailurePolicy.value,
    mode: dispatchMode.value,
    targets: dispatchTargets.value.map((target) => ({
      config: target.type === "sink" ? target.config : undefined,
      enabled: target.enabled,
      sinkCode: target.type === "sink" ? target.sinkCode : undefined,
      type: target.type,
    })),
  };
}

function addCleanField() {
  fieldCleanRows.value.push(createCleanField());
}

function applyFieldTemplate() {
  const schema = fieldTemplates.value.find(
    (item) => item.eventType === selectedFieldTemplate.value,
  );
  if (!schema) return;
  fieldCleanRows.value = schema.fields.map((field) =>
    createCleanField(
      field.jsonPath || field.name,
      field.type || "string",
      field.title || field.name,
    ),
  );
}

async function loadAgentFields(options: { silent?: boolean } = {}) {
  if (!form.id) {
    if (!options.silent) {
      message.warning("请先保存数据清洗任务，Agent 采集到字段后才能刷新");
    }
    return;
  }
  agentFieldSyncing.value = true;
  try {
    const data = await getDataIntegrationCleanTaskFieldListApi({ taskId: form.id });
    agentFieldTotal.value = data.items.length;
    agentFieldLastSyncedAt.value = new Date().toLocaleString();
    mergeSampleFields(data.items);
    if (data.items.length === 0) {
      if (!options.silent) {
        message.info("当前任务暂未采集到字段");
      }
      return;
    }
    if (!options.silent) {
      message.success(`已刷新 ${data.items.length} 个 Agent 采集字段`);
    }
  } finally {
    agentFieldSyncing.value = false;
  }
}

function mergeSampleFields(items: DataIntegrationApi.AgentFieldItem[]) {
  const existing = new Map(fieldCleanRows.value.map((field) => [field.name, field]));
  for (const item of items) {
    const name = item.fieldPath;
    const row = existing.get(name);
    if (row) {
      row.type = item.fieldType || row.type;
      row.sampleValues = item.sampleValues;
      row.totalCount = item.count;
      continue;
    }
    const next = {
      ...createCleanField(name, item.fieldType || "string", name),
      sampleValues: item.sampleValues,
      totalCount: item.count,
    };
    fieldCleanRows.value.push(next);
    existing.set(name, next);
  }
}

function loadNestedJsonExample() {
  if (!form.name) form.name = "嵌套 JSON 示例任务";
  if (!form.code) form.code = "nested-json-demo";
  configForm.payloadFormat = "json";
  fieldCleanRows.value = [
    {
      ...createCleanField("payload.user.id", "string", "用户ID"),
      sampleValues: ["1001"],
      totalCount: 1,
    },
    {
      ...createCleanField("payload.user.profile.email", "string", "邮箱"),
      sampleValues: ["alice@example.com"],
      totalCount: 1,
    },
    {
      ...createCleanField("payload.user.profile.tags", "array", "用户标签"),
      sampleValues: ['["vip","risk"]'],
      totalCount: 1,
    },
    {
      ...createCleanField("payload.device.ip", "string", "设备IP"),
      sampleValues: ["10.0.0.8"],
      totalCount: 1,
    },
    {
      ...createCleanField("payload.risk.score", "number", "风险分"),
      sampleValues: ["92"],
      totalCount: 1,
    },
  ];
  parseDepth.value = 4;
  message.success("已导入嵌套 JSON 示例字段");
}

async function sampleFields() {
  if (!form.sourceId) {
    message.warning("请先选择数据源");
    return;
  }
  const config = buildConfig();
  samplingFields.value = true;
  try {
    const data = await sampleDataIntegrationCleanTaskApi({
      id: form.id,
      cleanConfig: buildCleanConfig(),
      config,
      limit: configForm.sampleLimit,
      sourceId: form.sourceId,
      timeoutSeconds: configForm.sampleTimeoutSeconds,
    });
    mergeSampleFields(data.items);
    if (data.items.length === 0) {
      message.warning("本次未采样到字段，请检查数据源是否有历史数据或调整采样位点");
      return;
    }
    message.success(`已采样 ${data.items.length} 个字段`);
  } finally {
    samplingFields.value = false;
  }
}

function addDispatchTarget() {
  dispatchTargets.value.push({ config: {}, enabled: true, sinkCode: "", type: "sink" });
}

function removeDispatchTarget(index: number) {
  dispatchTargets.value.splice(index, 1);
  if (dispatchTargets.value.length === 0) {
    dispatchTargets.value.push({ config: {}, enabled: true, type: "strategy_engine" });
  }
}

function normalizeSinkSlug() {
  return (
    String(form.code || form.name || selectedSourceType.value || "rule-sink")
      .trim()
      .toLowerCase()
      .replaceAll(/[^a-z0-9_-]+/g, "-")
      .replaceAll(/^-+|-+$/g, "") || "rule-sink"
  );
}

function findSink(sinkCode?: string) {
  return sinks.value.find((item) => item.code === sinkCode);
}

function selectedDispatchSinkType(target: DispatchTargetForm) {
  return findSink(target.sinkCode)?.sinkType ?? "";
}

function buildDefaultDispatchTargetConfig(
  sink?: DataIntegrationApi.SinkItem,
  existing: Record<string, any> = {},
) {
  const sinkConfig = sink?.config ?? {};
  const slug = normalizeSinkSlug();
  const sinkType = sink?.sinkType ?? "";
  const defaults: Record<string, any> = (() => {
    switch (sinkType) {
      case "elasticsearch":
      case "opensearch": {
        return { index: `${slug}-events` };
      }
      case "http": {
        return { path: sinkConfig.path ?? "", timeoutSeconds: sinkConfig.timeoutSeconds ?? 5 };
      }
      case "kafka": {
        return {
          keyTemplate: sinkConfig.keyTemplate ?? "{{eventType}}",
          topic: `${slug}-events`,
        };
      }
      case "s3": {
        return {
          bucket: sinkConfig.bucket ?? configForm.bucket ?? "cleaned-events",
          keyTemplate: `${slug}/{{eventId}}.json`,
        };
      }
      case "splunk": {
        return {
          index: slug,
          source: form.code || slug,
          sourcetype: sinkConfig.sourcetype ?? "_json",
        };
      }
      default: {
        return { messageTemplate: sinkConfig.messageTemplate ?? "策略告警：{{message}}" };
      }
    }
  })();
  return { ...defaults, ...existing };
}

function handleDispatchTypeChange(target: DispatchTargetForm) {
  if (target.type === "strategy_engine") {
    target.sinkCode = undefined;
    target.config = {};
  } else {
    target.config = buildDefaultDispatchTargetConfig(findSink(target.sinkCode));
  }
}

function handleDispatchSinkChange(target: DispatchTargetForm) {
  target.config = buildDefaultDispatchTargetConfig(findSink(target.sinkCode), target.config);
}

function applySourceTemplate(sourceId: string) {
  form.sourceId = sourceId;
  form.config = taskTemplates[selectedSourceType.value] ?? {};
  resetConfig(selectedSourceType.value);
}

async function loadSources() {
  const data = await getDataIntegrationSourceListApi({ page: 1, pageSize: 100 });
  sources.value = data.items;
}

async function loadSinks() {
  const data = await getDataIntegrationSinkListApi({ page: 1, pageSize: 100, status: 1 });
  sinks.value = data.items;
}

async function loadFieldTemplates() {
  fieldTemplates.value = await getDataIntegrationFieldTemplateListApi({ status: 1 });
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getDataIntegrationCleanTaskListApi({
      broker: searchForm.broker || undefined,
      bucket: searchForm.bucket || undefined,
      groupId: searchForm.groupId || undefined,
      keyword: searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      path: searchForm.path || undefined,
      prefix: searchForm.prefix || undefined,
      sourceId: searchForm.sourceId,
      sourceType: searchForm.sourceType,
      status: searchForm.status,
      topic: searchForm.topic || undefined,
      username: searchForm.username || undefined,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  pagination.current = 1;
  selectedRowKeys.value = [];
  loadData();
}

function handleResetSearch() {
  Object.assign(searchForm, {
    broker: "",
    bucket: "",
    groupId: "",
    keyword: "",
    path: "",
    prefix: "",
    sourceId: undefined,
    sourceType: undefined,
    status: undefined,
    topic: "",
    username: "",
  });
  pagination.current = 1;
  selectedRowKeys.value = [];
  loadData();
}

function currentFilterParams() {
  return {
    broker: searchForm.broker || undefined,
    bucket: searchForm.bucket || undefined,
    filterStatus: searchForm.status,
    groupId: searchForm.groupId || undefined,
    keyword: searchForm.keyword || undefined,
    path: searchForm.path || undefined,
    prefix: searchForm.prefix || undefined,
    sourceId: searchForm.sourceId,
    sourceType: searchForm.sourceType,
    topic: searchForm.topic || undefined,
    username: searchForm.username || undefined,
  };
}

function resetForm() {
  const firstSource = sources.value[0];
  Object.assign(form, {
    code: "",
    id: undefined,
    name: "",
    remark: "",
    sourceId: firstSource?.id ?? "",
    status: 1,
  });
  applySourceTemplate(form.sourceId);
  currentEditorStep.value = 0;
  selectedFieldTemplate.value = undefined;
  cleanErrorPolicy.value = "skip";
  cleanExtraSteps.value = [];
  fieldCleanRows.value = defaultCleanFields();
  agentFieldTotal.value = 0;
  agentFieldLastSyncedAt.value = "";
  parseDepth.value = undefined;
  normalizeFilterConfig();
  normalizeDispatchConfig();
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: DataIntegrationApi.CleanTaskItem) {
  Object.assign(form, record);
  resetConfig(record.sourceType, record.config ?? {});
  cleanErrorPolicy.value = record.cleanErrorPolicy || "skip";
  selectedFieldTemplate.value = record.eventType || undefined;
  normalizeCleanFields(record.cleanConfig ?? {});
  normalizeDispatchConfig(record.dispatchConfig ?? {});
  currentEditorStep.value = 0;
  editOpen.value = true;
  void loadAgentFields({ silent: true });
}

function handleEditorNext() {
  if (currentEditorStep.value === 0 && (!form.name || !form.code || !form.sourceId)) {
    message.warning("请先完成集成配置");
    return;
  }
  if (currentEditorStep.value < editorStepItems.length - 1) {
    currentEditorStep.value += 1;
  }
}

function handleEditorPrev() {
  if (currentEditorStep.value > 0) {
    currentEditorStep.value -= 1;
  }
}

async function handleSave() {
  const config = buildConfig();
  saving.value = true;
  try {
    const { eventType: _eventType, ...payload } = form;
    await editDataIntegrationCleanTaskApi({
      ...payload,
      cleanConfig: buildCleanConfig(),
      cleanEnabled: hasActiveCleanConfig(),
      cleanErrorPolicy: cleanErrorPolicy.value,
      config,
      dispatchConfig: buildDispatchConfig(),
    });
    message.success("操作成功");
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

async function handleTest() {
  const config = buildConfig();
  const res = await testDataIntegrationCleanTaskApi({ config, sourceId: form.sourceId });
  if (res.success) message.success(res.message);
  else message.error(res.message);
}

async function handleStatus(record: DataIntegrationApi.CleanTaskItem) {
  await setDataIntegrationCleanTaskStatusApi(record.id, record.status === 1 ? 0 : 1);
  message.success("操作成功");
  await loadData();
}

async function runBulkStatus(status: number, all: boolean) {
  bulkLoading.value = true;
  try {
    await setDataIntegrationCleanTaskStatusApi({
      ...(all ? { all: true, ...currentFilterParams() } : { ids: selectedRowKeys.value }),
      status,
    });
    selectedRowKeys.value = [];
    message.success("操作成功");
    await loadData();
  } finally {
    bulkLoading.value = false;
  }
}

function handleBulkStatus(status: number, all = false) {
  const actionText = status === 1 ? "启用" : "停用";
  Modal.confirm({
    content: all
      ? `确定要${actionText}当前筛选条件下的全部 ${pagination.total} 个数据清洗任务吗？`
      : `确定要${actionText}已选中的 ${selectedCount.value} 个数据清洗任务吗？`,
    title: all ? `一键${actionText}` : `批量${actionText}`,
    async onOk() {
      await runBulkStatus(status, all);
    },
  });
}

async function runBulkDelete(all: boolean) {
  bulkLoading.value = true;
  try {
    await deleteDataIntegrationCleanTaskApi(
      all ? { all: true, ...currentFilterParams() } : { ids: selectedRowKeys.value },
    );
    selectedRowKeys.value = [];
    message.success("操作成功");
    await loadData();
  } finally {
    bulkLoading.value = false;
  }
}

function handleBulkDelete(all = false) {
  Modal.confirm({
    content: all
      ? `确定要删除当前筛选条件下的全部 ${pagination.total} 个数据清洗任务吗？`
      : `确定要删除已选中的 ${selectedCount.value} 个数据清洗任务吗？`,
    okButtonProps: { danger: true },
    title: all ? "一键删除" : "批量删除",
    async onOk() {
      await runBulkDelete(all);
    },
  });
}

function handleDelete(record: DataIntegrationApi.CleanTaskItem) {
  Modal.confirm({
    content: `确定要删除数据清洗"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteDataIntegrationCleanTaskApi([record.id]);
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
  await loadSinks();
  await loadFieldTemplates();
  await loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card>
      <div
        class="rule-ingest-search-grid mb-3 grid grid-cols-1 gap-2 md:grid-cols-3 xl:grid-cols-6"
      >
        <a-input v-model:value="searchForm.keyword" allow-clear placeholder="搜索集成名称/编码" />
        <a-select
          v-model:value="searchForm.sourceId"
          :options="sourceFilterOptions"
          allow-clear
          show-search
          option-filter-prop="label"
          placeholder="数据源"
        />
        <a-select
          v-model:value="searchForm.sourceType"
          :options="sourceTypes"
          allow-clear
          placeholder="数据源类型"
        />
        <a-select v-model:value="searchForm.status" allow-clear placeholder="状态">
          <a-select-option :value="1">启用</a-select-option>
          <a-select-option :value="0">停用</a-select-option>
        </a-select>
        <a-input v-model:value="searchForm.topic" allow-clear placeholder="Topic" />
        <a-input v-model:value="searchForm.groupId" allow-clear placeholder="Group ID" />
        <a-input v-model:value="searchForm.broker" allow-clear placeholder="Broker 地址" />
        <a-input v-model:value="searchForm.username" allow-clear placeholder="Kafka 账号" />
        <a-input v-model:value="searchForm.bucket" allow-clear placeholder="Bucket" />
        <a-input v-model:value="searchForm.prefix" allow-clear placeholder="Prefix" />
        <a-input v-model:value="searchForm.path" allow-clear placeholder="日志路径" />
        <div class="rule-ingest-search-actions flex justify-end gap-2">
          <a-button type="primary" @click="handleSearch">搜索</a-button>
          <a-button @click="handleResetSearch">重置</a-button>
        </div>
      </div>
      <div class="rule-ingest-action-bar mb-4 flex flex-wrap items-center justify-between gap-2">
        <a-space class="rule-ingest-bulk-actions" wrap>
          <a-button
            :disabled="selectedCount === 0"
            :loading="bulkLoading"
            @click="handleBulkStatus(1)"
          >
            批量启用
          </a-button>
          <a-button
            :disabled="selectedCount === 0"
            :loading="bulkLoading"
            @click="handleBulkStatus(0)"
          >
            批量停用
          </a-button>
          <a-button
            danger
            :disabled="selectedCount === 0"
            :loading="bulkLoading"
            @click="handleBulkDelete()"
          >
            批量删除
          </a-button>
          <a-button :disabled="!hasRows" :loading="bulkLoading" @click="handleBulkStatus(1, true)">
            一键启用
          </a-button>
          <a-button :disabled="!hasRows" :loading="bulkLoading" @click="handleBulkStatus(0, true)">
            一键停用
          </a-button>
          <a-button
            danger
            :disabled="!hasRows"
            :loading="bulkLoading"
            @click="handleBulkDelete(true)"
          >
            一键删除
          </a-button>
        </a-space>
        <a-button class="rule-ingest-create-action ml-auto" type="primary" @click="handleAdd">
          新增数据清洗
        </a-button>
      </div>
      <a-alert
        class="mb-4"
        message="数据清洗负责消费输入数据、执行清洗步骤，并把标准事件发送到策略引擎或多个输出目标。选择数据源后，Kafka topic/groupId、S3 bucket/prefix、日志 path 等运行参数会按类型展示为可视化表单；字段模板只用于清洗字段映射，事件类型由接入数据中的 eventType 决定。"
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
        :row-selection="rowSelection"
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
      title="数据清洗配置"
      wrap-class-name="rule-clean-modal-wrap"
      width="min(1440px, calc(100vw - 48px))"
      @ok="handleSave"
    >
      <div class="rule-clean-modal-body">
        <a-form :label-col="{ span: 4 }" :wrapper-col="{ span: 19 }">
          <a-steps
            :current="currentEditorStep"
            :items="editorStepItems"
            class="rule-clean-editor-steps"
          />
          <div v-show="currentEditorStep === 0" class="rule-clean-editor-step">
            <a-form-item label="名称" required><a-input v-model:value="form.name" /></a-form-item>
            <a-form-item label="编码" required>
              <a-input v-model:value="form.code" placeholder="如 risk-kafka-task" />
            </a-form-item>
            <a-divider orientation="left">输入配置</a-divider>
            <a-form-item label="数据源" required>
              <a-select
                v-model:value="form.sourceId"
                :options="sourceOptions"
                @change="applySourceTemplate"
              />
            </a-form-item>
            <template v-if="selectedSourceType === 'kafka'">
              <a-form-item label="Topic" required>
                <a-input v-model:value="configForm.topic" />
              </a-form-item>
              <a-form-item label="Group ID" required>
                <a-input
                  v-model:value="configForm.groupId"
                  :placeholder="`默认 ${defaultKafkaGroupId()}`"
                />
              </a-form-item>
              <a-form-item label="起始位置">
                <a-select v-model:value="configForm.startMode" :options="kafkaStartModeOptions" />
              </a-form-item>
              <a-form-item v-if="configForm.startMode === 'specific'" label="起始 Offset">
                <a-input-number v-model:value="configForm.startOffset" class="w-full" :min="0" />
              </a-form-item>
              <a-form-item label="采样位置">
                <a-select v-model:value="configForm.sampleMode" :options="kafkaSampleModeOptions" />
              </a-form-item>
              <a-form-item v-if="configForm.sampleMode === 'specific'" label="采样 Offset">
                <a-input-number v-model:value="configForm.startOffset" class="w-full" :min="0" />
              </a-form-item>
              <a-form-item label="采样数量">
                <a-input-number v-model:value="configForm.sampleLimit" class="w-full" :min="1" />
              </a-form-item>
              <a-form-item label="采样超时秒数">
                <a-input-number
                  v-model:value="configForm.sampleTimeoutSeconds"
                  class="w-full"
                  :min="1"
                />
              </a-form-item>
              <a-form-item label="最小读取字节">
                <a-input-number v-model:value="configForm.minBytes" class="w-full" :min="1" />
              </a-form-item>
              <a-form-item label="最大读取字节">
                <a-input-number v-model:value="configForm.maxBytes" class="w-full" :min="1" />
              </a-form-item>
              <a-form-item label="最大等待秒数">
                <a-input-number v-model:value="configForm.maxWaitSeconds" class="w-full" :min="1" />
              </a-form-item>
            </template>
            <template v-else-if="selectedSourceType === 's3'">
              <a-form-item label="Bucket" required>
                <a-input v-model:value="configForm.bucket" />
              </a-form-item>
              <a-form-item label="Prefix">
                <a-input v-model:value="configForm.prefix" />
              </a-form-item>
              <a-form-item label="批量对象数">
                <a-input-number v-model:value="configForm.maxObjects" class="w-full" :min="1" />
              </a-form-item>
            </template>
            <template v-else-if="selectedSourceType === 'log'">
              <a-form-item label="日志路径" required>
                <a-input v-model:value="configForm.path" />
              </a-form-item>
              <a-form-item label="最大字节数">
                <a-input-number v-model:value="configForm.maxBytes" class="w-full" :min="1" />
              </a-form-item>
            </template>
            <template v-else-if="selectedSourceType === 'http'">
              <a-form-item label="任务 Token">
                <a-input v-model:value="configForm.token" />
              </a-form-item>
              <a-form-item label="限流/秒">
                <a-input-number v-model:value="configForm.rateLimit" class="w-full" :min="1" />
              </a-form-item>
            </template>
            <a-alert
              v-else
              class="mb-4"
              message="手动数据源不需要额外集成参数。"
              show-icon
              type="info"
            />
            <template v-if="selectedSourceType !== 'manual'">
              <a-divider orientation="left">日志格式</a-divider>
              <a-form-item label="日志格式" required>
                <a-select
                  v-model:value="configForm.payloadFormat"
                  :options="payloadFormatOptions"
                  placeholder="payloadFormat"
                />
              </a-form-item>
              <template v-if="configForm.payloadFormat === 'text'">
                <a-form-item label="分隔符">
                  <a-select
                    v-model:value="configForm.textDelimiter"
                    :options="textDelimiterOptions"
                    placeholder="textDelimiter"
                  />
                </a-form-item>
                <a-form-item label="文本表头">
                  <a-textarea
                    v-model:value="configForm.textHeader"
                    :auto-size="{ minRows: 2, maxRows: 4 }"
                    placeholder="textHeader，不填写时使用第一行非空日志作为表头"
                  />
                </a-form-item>
              </template>
              <a-form-item label="抽样比例">
                <a-input-number
                  v-model:value="configForm.sampleRatio"
                  class="rule-clean-sample-ratio"
                  :max="100"
                  :min="0"
                  placeholder="100"
                />
                <div class="rule-clean-form-help">
                  只影响输出到下游的数据比例，默认 100% 全量输出。
                </div>
              </a-form-item>
            </template>
            <a-form-item label="状态">
              <a-switch v-model:checked="form.status" :checked-value="1" :un-checked-value="0" />
            </a-form-item>
            <a-form-item label="备注">
              <a-textarea v-model:value="form.remark" :auto-size="{ minRows: 2, maxRows: 4 }" />
            </a-form-item>
          </div>
          <div v-show="currentEditorStep === 1" class="rule-clean-editor-step">
            <a-divider orientation="left">数据清洗</a-divider>
            <a-alert
              class="mb-4"
              message="字段动作或过滤规则配置后会自动生效；没有配置时原始数据会直接进入输出配置。"
              show-icon
              type="info"
            />
            <a-form-item label="异常策略">
              <a-select v-model:value="cleanErrorPolicy" :options="cleanErrorPolicies" />
              <div class="rule-clean-form-help">
                保留原始数据会输出原始数据到下游；跳过异常数据只记录失败日志；停止当前任务会中断本轮执行。
              </div>
            </a-form-item>
            <a-form-item label="解析深度">
              <a-input-number
                v-model:value="parseDepth"
                class="rule-clean-parse-depth"
                :min="1"
                placeholder="默认不限制"
              />
              <div class="rule-clean-form-help">
                parseDepth 只限制 JSON 嵌套字段展开深度；默认不限制，超过深度的对象会作为整体保留。
              </div>
            </a-form-item>
            <a-divider orientation="left">过滤规则</a-divider>
            <a-form-item label="启用过滤">
              <a-switch v-model:checked="filterEnabled" />
              <div class="rule-clean-form-help">
                过滤字段来自当前任务的合并字段；请先采样或刷新采集字段，再按字段配置 AND / OR 条件。
              </div>
            </a-form-item>
            <div v-if="filterEnabled" class="rule-clean-filter-panel">
              <div class="rule-clean-filter-top">
                <span>组间关系</span>
                <a-radio-group v-model:value="filterLogic" button-style="solid">
                  <a-radio-button
                    v-for="item in filterLogicOptions"
                    :key="item.value"
                    :value="item.value"
                  >
                    {{ item.label }}
                  </a-radio-button>
                </a-radio-group>
                <a-button type="primary" ghost @click="addFilterGroup">添加条件组</a-button>
              </div>
              <div
                v-for="(group, groupIndex) in filterGroups"
                :key="groupIndex"
                class="rule-clean-filter-group"
              >
                <div class="rule-clean-filter-group-head">
                  <span>条件组 {{ groupIndex + 1 }}</span>
                  <a-radio-group v-model:value="group.logic" button-style="solid" size="small">
                    <a-radio-button
                      v-for="item in filterLogicOptions"
                      :key="item.value"
                      :value="item.value"
                    >
                      {{ item.label }}
                    </a-radio-button>
                  </a-radio-group>
                  <a-button type="primary" size="small" @click="addFilterCondition(group)">
                    添加条件
                  </a-button>
                  <a-button danger size="small" type="link" @click="removeFilterGroup(groupIndex)">
                    删除组
                  </a-button>
                </div>
                <div
                  v-for="(condition, conditionIndex) in group.conditions"
                  :key="conditionIndex"
                  class="rule-clean-filter-row"
                >
                  <a-select
                    v-model:value="condition.field"
                    :options="cleanFieldOptions"
                    allow-clear
                    placeholder="字段"
                    show-search
                    option-filter-prop="label"
                  />
                  <a-select
                    v-model:value="condition.operator"
                    :options="filterOperatorOptions"
                    placeholder="操作符"
                  />
                  <a-input
                    v-if="!['empty', 'not_empty'].includes(condition.operator)"
                    v-model:value="condition.value"
                    placeholder="值，in/not_in 可用逗号分隔"
                  />
                  <a-input
                    v-if="condition.operator === 'between'"
                    v-model:value="condition.valueTo"
                    placeholder="结束值"
                  />
                  <a-button
                    danger
                    type="link"
                    @click="removeFilterCondition(group, conditionIndex)"
                  >
                    删除
                  </a-button>
                </div>
              </div>
            </div>
            <a-divider orientation="left">字段清洗</a-divider>
            <a-alert class="mb-4" :message="fieldSourceSummary" show-icon type="info">
              <template #description>
                字段来源为手动采样和 Agent 上报的字段画像，系统会按字段路径合并后展示在这里。
                <span v-if="agentFieldLastSyncedAt">最近刷新：{{ agentFieldLastSyncedAt }}</span>
              </template>
            </a-alert>
            <div class="rule-clean-field-toolbar">
              <a-select
                v-model:value="selectedFieldTemplate"
                :options="eventSchemaOptions"
                allow-clear
                class="rule-clean-field-template"
                option-filter-prop="label"
                placeholder="字段模板"
                show-search
                @change="applyFieldTemplate"
              />
              <a-button @click="applyFieldTemplate">导入字段</a-button>
              <a-button :loading="samplingFields" type="primary" @click="sampleFields">
                采样字段
              </a-button>
              <a-button :loading="agentFieldSyncing" @click="() => loadAgentFields()">
                刷新采集字段
              </a-button>
              <a-button @click="loadNestedJsonExample">导入嵌套 JSON 示例</a-button>
              <a-button type="primary" ghost @click="addCleanField">添加字段</a-button>
            </div>
            <a-empty
              v-if="fieldCleanRows.length === 0"
              class="rule-clean-empty-fields"
              description="还没有原始字段，请先采样历史数据，或等待 Agent 上报字段后刷新。"
            >
              <a-button :loading="samplingFields" type="primary" @click="sampleFields">
                采样字段
              </a-button>
            </a-empty>
            <div class="rule-clean-field-table">
              <div class="rule-clean-field-head">
                <span>原始字段</span>
                <span>字段类型</span>
                <span>启用</span>
                <span>字段名称</span>
                <span>清洗功能</span>
                <span>参数</span>
              </div>
              <div
                v-for="(field, index) in fieldCleanRows"
                :key="`${field.name}-${index}`"
                class="rule-clean-field-row"
              >
                <div class="rule-clean-origin-field">
                  <strong>{{ field.name || "-" }}</strong>
                </div>
                <a-select v-model:value="field.type" :options="fieldTypeOptions" />
                <a-switch v-model:checked="field.enabled" />
                <div class="rule-clean-field-name">
                  <a-input v-model:value="field.name" placeholder="字段路径，如 payload.ip" />
                </div>
                <a-select
                  v-model:value="field.actions"
                  :options="fieldCleanActionOptions"
                  mode="multiple"
                  option-filter-prop="label"
                  placeholder="清洗功能"
                />
                <div class="rule-clean-field-params">
                  <a-input
                    v-if="field.actions.includes('rename')"
                    v-model:value="field.target"
                    placeholder="目标字段"
                  />
                  <a-input
                    v-if="field.actions.includes('default')"
                    v-model:value="field.defaultValue"
                    placeholder="默认值"
                  />
                  <a-input
                    v-if="field.actions.includes('set_field')"
                    v-model:value="field.setValue"
                    placeholder="设置值"
                  />
                  <template v-if="field.actions.includes('regex_replace')">
                    <a-input v-model:value="field.pattern" placeholder="正则表达式" />
                    <a-input v-model:value="field.replacement" placeholder="替换为" />
                  </template>
                  <a-select
                    v-if="field.actions.includes('mask')"
                    v-model:value="field.maskMode"
                    class="rule-clean-mask-mode"
                  >
                    <a-select-option value="redact">替换</a-select-option>
                    <a-select-option value="hash">哈希</a-select-option>
                  </a-select>
                </div>
              </div>
            </div>
          </div>
          <div v-show="currentEditorStep === 2" class="rule-clean-editor-step">
            <a-divider orientation="left">输出配置</a-divider>
            <a-form-item label="失败策略">
              <a-select v-model:value="dispatchFailurePolicy">
                <a-select-option value="continue">继续其他下游</a-select-option>
                <a-select-option value="stop">失败即停止</a-select-option>
              </a-select>
            </a-form-item>
            <div class="rule-ingest-dispatch-list">
              <div
                v-for="(target, index) in dispatchTargets"
                :key="index"
                class="rule-ingest-dispatch-row"
              >
                <a-switch v-model:checked="target.enabled" />
                <a-select
                  v-model:value="target.type"
                  :options="dispatchTargetTypes"
                  class="rule-ingest-dispatch-type"
                  @change="handleDispatchTypeChange(target)"
                />
                <a-select
                  v-if="target.type === 'sink'"
                  v-model:value="target.sinkCode"
                  :options="sinkOptions"
                  allow-clear
                  show-search
                  option-filter-prop="label"
                  placeholder="选择输出目标"
                  @change="handleDispatchSinkChange(target)"
                />
                <span v-else class="rule-ingest-rule-target">进入策略引擎</span>
                <a-button danger type="link" @click="removeDispatchTarget(index)">删除</a-button>
                <div v-if="target.type === 'sink'" class="rule-ingest-dispatch-config">
                  <template v-if="selectedDispatchSinkType(target) === 'kafka'">
                    <a-input v-model:value="target.config.topic" placeholder="输出 Topic" />
                    <a-input v-model:value="target.config.keyTemplate" placeholder="Key 模板" />
                  </template>
                  <template v-else-if="selectedDispatchSinkType(target) === 's3'">
                    <a-input v-model:value="target.config.bucket" placeholder="Bucket" />
                    <a-input v-model:value="target.config.keyTemplate" placeholder="Object Key" />
                  </template>
                  <template
                    v-else-if="
                      selectedDispatchSinkType(target) === 'elasticsearch' ||
                      selectedDispatchSinkType(target) === 'opensearch'
                    "
                  >
                    <a-input v-model:value="target.config.index" placeholder="输出 Index" />
                  </template>
                  <template v-else-if="selectedDispatchSinkType(target) === 'splunk'">
                    <a-input v-model:value="target.config.index" placeholder="输出 Index" />
                    <a-input v-model:value="target.config.source" placeholder="Source" />
                    <a-input v-model:value="target.config.sourcetype" placeholder="SourceType" />
                  </template>
                  <template v-else-if="selectedDispatchSinkType(target) === 'http'">
                    <a-input v-model:value="target.config.path" placeholder="请求路径" />
                    <a-input-number
                      v-model:value="target.config.timeoutSeconds"
                      class="w-full"
                      :min="1"
                      placeholder="超时秒数"
                    />
                  </template>
                  <template v-else>
                    <a-input v-model:value="target.config.messageTemplate" placeholder="消息模板" />
                  </template>
                </div>
              </div>
              <a-button
                class="rule-ingest-add-dispatch"
                type="primary"
                ghost
                @click="addDispatchTarget"
              >
                添加下游
              </a-button>
            </div>
          </div>
        </a-form>
      </div>
      <template #footer>
        <a-button @click="editOpen = false">取消</a-button>
        <a-button v-if="currentEditorStep > 0" @click="handleEditorPrev">上一步</a-button>
        <a-button v-if="currentEditorStep < 2" type="primary" @click="handleEditorNext">
          下一步
        </a-button>
        <a-button v-else @click="handleTest">测试配置</a-button>
        <a-button
          v-if="currentEditorStep === 2"
          :loading="saving"
          type="primary"
          @click="handleSave"
        >
          完成
        </a-button>
      </template>
    </a-modal>
  </div>
</template>

<style scoped>
.rule-clean-modal-body {
  max-height: calc(100vh - 180px);
  padding-right: 4px;
  overflow-y: auto;
}

.rule-clean-editor-steps {
  margin: 4px 0 24px;
}

.rule-clean-editor-step {
  min-height: 420px;
}

.rule-clean-field-toolbar {
  display: flex;
  gap: 8px;
  padding-left: 104px;
  margin-bottom: 12px;
}

.rule-clean-field-template {
  flex: 1;
  min-width: 240px;
}

.rule-clean-empty-fields {
  padding: 24px 0;
  margin-left: 104px;
  border: 1px dashed hsl(var(--border));
  border-radius: 8px;
}

.rule-clean-filter-panel {
  padding-left: 104px;
  margin-bottom: 16px;
}

.rule-clean-form-help {
  margin-top: 4px;
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.rule-clean-parse-depth,
.rule-clean-sample-ratio {
  width: 260px;
  max-width: 100%;
}

.rule-clean-filter-top,
.rule-clean-filter-group-head {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 10px;
}

.rule-clean-filter-group {
  padding: 12px;
  margin-bottom: 10px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}

.rule-clean-filter-row {
  display: grid;
  grid-template-columns: minmax(160px, 1fr) 150px minmax(180px, 1fr) minmax(120px, 0.7fr) 56px;
  gap: 8px;
  align-items: center;
  margin-top: 8px;
}

.rule-clean-field-table {
  margin-left: 104px;
  overflow-x: auto;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
}

.rule-clean-field-head,
.rule-clean-field-row {
  display: grid;
  grid-template-columns:
    minmax(150px, 0.9fr) 108px 52px minmax(150px, 0.9fr) minmax(170px, 1fr)
    minmax(200px, 1.1fr);
  gap: 8px;
  align-items: center;
  min-width: 860px;
}

.rule-clean-field-head {
  padding: 10px 12px;
  font-weight: 500;
  color: hsl(var(--muted-foreground));
  background: hsl(var(--muted));
}

.rule-clean-field-row {
  padding: 10px 12px;
  border-top: 1px solid hsl(var(--border));
}

.rule-clean-field-name,
.rule-clean-field-params {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.rule-clean-field-name {
  grid-template-columns: minmax(0, 1fr);
}

.rule-clean-origin-field {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.rule-clean-origin-field strong,
.rule-clean-origin-field span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rule-clean-origin-field span {
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.rule-clean-mask-mode {
  width: 120px;
}

.rule-ingest-dispatch-list {
  padding-left: 104px;
  margin-bottom: 16px;
}

.rule-ingest-dispatch-row {
  display: grid;
  grid-template-columns: 48px 160px minmax(0, 1fr) auto;
  gap: 8px;
  align-items: center;
  margin-bottom: 8px;
}

.rule-ingest-dispatch-config {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  grid-column: 3 / 4;
  gap: 8px;
}

.rule-ingest-rule-target {
  color: hsl(var(--muted-foreground));
}

.rule-ingest-add-dispatch {
  width: 100%;
}
</style>
