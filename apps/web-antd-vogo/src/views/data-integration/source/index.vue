<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  type DataIntegrationApi,
  deleteDataIntegrationOutputSourceApi,
  deleteDataIntegrationSourceApi,
  editDataIntegrationOutputSourceApi,
  editDataIntegrationSourceApi,
  getDataIntegrationOutputSourceListApi,
  getDataIntegrationSourceListApi,
  setDataIntegrationOutputSourceStatusApi,
  setDataIntegrationSourceStatusApi,
  testDataIntegrationOutputSourceApi,
  testDataIntegrationSourceApi,
} from "#/api/data-integration/data-integration";

defineOptions({ name: "DataIntegrationSource" });

type SourceKind = "input" | "output";

interface UnifiedSourceItem {
  code: string;
  config?: Record<string, any>;
  connectorType: string;
  createdAt: string;
  id: string;
  name: string;
  remark: string;
  rowKey: string;
  sourceKind: SourceKind;
  status: number;
}

const kindOptions = [
  { label: "输入", value: "input" },
  { label: "输出", value: "output" },
];

const inputTypes = [
  { label: "HTTP", value: "http" },
  { label: "Kafka", value: "kafka" },
  { label: "S3", value: "s3" },
  { label: "日志", value: "log" },
  { label: "手动", value: "manual" },
];

const outputTypes = [
  { label: "HTTP Webhook", value: "http" },
  { label: "Kafka", value: "kafka" },
  { label: "Feishu/Lark 飞书群机器人", value: "feishu" },
  { label: "Lark", value: "lark" },
  { label: "S3", value: "s3" },
  { label: "Elasticsearch", value: "elasticsearch" },
  { label: "OpenSearch", value: "opensearch" },
  { label: "Splunk HEC", value: "splunk" },
  { label: "日志", value: "log" },
];

const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<UnifiedSourceItem[]>([]);
const listPageSize = 100;
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const testMessage = ref("Vogo 策略引擎测试告警");
const searchForm = reactive({
  connectorType: undefined as string | undefined,
  keyword: "",
  sourceKind: undefined as SourceKind | undefined,
  status: undefined as number | undefined,
});
const form = reactive({
  code: "",
  id: undefined as string | undefined,
  name: "",
  remark: "",
  sourceKind: "input" as SourceKind,
  status: 1,
  type: "http",
});
const configForm = reactive({
  accessKey: "",
  authMode: "none",
  authHeader: "",
  basePath: "./logs",
  baseUrl: "https://example.com",
  bucket: "cleaned-events",
  brokers: "127.0.0.1:9092",
  caCert: "",
  clientCert: "",
  clientKey: "",
  description: "",
  endpoint: "https://s3.example.com",
  hecUrl: "https://splunk.example.com:8088/services/collector/event",
  insecureSkipVerify: false,
  level: "warning",
  messageTemplate: "策略告警：{{message}}",
  region: "us-east-1",
  secret: "",
  secretKey: "",
  credentialMode: "role",
  sessionToken: "",
  timeoutSeconds: 5,
  tls: false,
  token: "",
  username: "",
  password: "",
  webhook: "https://open.feishu.cn/open-apis/bot/v2/hook/xxxx",
});

const connectorOptions = computed(() => {
  if (searchForm.sourceKind === "output") return outputTypes;
  if (searchForm.sourceKind === "input") return inputTypes;
  return [
    ...inputTypes,
    ...outputTypes.filter((item) => !inputTypes.some((input) => input.value === item.value)),
  ];
});
const formTypeOptions = computed(() => (form.sourceKind === "input" ? inputTypes : outputTypes));
const isInput = computed(() => form.sourceKind === "input");
const kafkaAuthNeedsPassword = computed(
  () => form.type === "kafka" && !["none", "oauthbearer"].includes(configForm.authMode),
);
const kafkaAuthNeedsToken = computed(
  () => form.type === "kafka" && configForm.authMode === "oauthbearer",
);

const columns = [
  { dataIndex: "sourceKind", title: "用途", width: 90 },
  { dataIndex: "name", title: "数据源名称" },
  { dataIndex: "code", title: "编码", width: 160 },
  { dataIndex: "connectorType", title: "类型", width: 130 },
  { dataIndex: "status", title: "状态", width: 90 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 220 },
];

function splitList(value: string) {
  return value
    .split(",")
    .map((item) => item.trim())
    .filter(Boolean);
}

function kafkaConfigValue(config: Record<string, any>, key: string, fallback = "") {
  return config[key] ?? config.sasl?.[key] ?? fallback;
}

function normalizeKafkaAuthMode(config: Record<string, any>) {
  const mode = String(
    kafkaConfigValue(config, "authMode", kafkaConfigValue(config, "mechanism", "none")),
  )
    .toLowerCase()
    .replaceAll("_", "-");
  if (mode === "sasl/plain" || mode === "sasl-plain") return "plain";
  if (mode === "scram-sha256") return "scram-sha-256";
  if (mode === "scram-sha512") return "scram-sha-512";
  if (mode === "oauth" || mode === "oauth-bearer" || mode === "sasl/oauthbearer")
    return "oauthbearer";
  return mode || "none";
}

function buildKafkaConfig(includeTimeout = false) {
  const config: Record<string, any> = {
    authMode: configForm.authMode,
    brokers: splitList(configForm.brokers),
    tls: configForm.tls,
  };
  if (includeTimeout) config.timeoutSeconds = configForm.timeoutSeconds;
  if (configForm.authMode !== "none") {
    if (configForm.authMode === "oauthbearer") {
      config.token = configForm.token;
    } else {
      config.username = configForm.username;
      config.password = configForm.password;
    }
  }
  if (configForm.tls) {
    config.insecureSkipVerify = configForm.insecureSkipVerify;
    config.caCert = configForm.caCert;
    config.clientCert = configForm.clientCert;
    config.clientKey = configForm.clientKey;
  }
  return config;
}

function resetConfig(kind: SourceKind, type: string, config: Record<string, any> = {}) {
  Object.assign(configForm, {
    accessKey: config.accessKey ?? "",
    authMode: normalizeKafkaAuthMode(config),
    authHeader: config.headers?.Authorization ?? "",
    basePath: config.basePath ?? "./logs",
    baseUrl: config.baseUrl ?? "https://example.com",
    bucket: config.bucket ?? "cleaned-events",
    brokers: Array.isArray(config.brokers) ? config.brokers.join(",") : "127.0.0.1:9092",
    caCert: config.caCert ?? "",
    clientCert: config.clientCert ?? "",
    clientKey: config.clientKey ?? "",
    description: config.description ?? "",
    endpoint: config.endpoint ?? "https://s3.example.com",
    hecUrl:
      config.hecUrl ?? config.url ?? "https://splunk.example.com:8088/services/collector/event",
    insecureSkipVerify: Boolean(config.insecureSkipVerify),
    level: config.level ?? "warning",
    messageTemplate: config.messageTemplate ?? (kind === "output" ? "策略告警：{{message}}" : ""),
    password: kafkaConfigValue(config, "password"),
    region: config.region ?? "us-east-1",
    secret: config.secret ?? "",
    secretKey: config.secretKey ?? "",
    credentialMode:
      config.credentialMode ?? (config.accessKey || config.secretKey ? "static" : "role"),
    sessionToken: config.sessionToken ?? "",
    timeoutSeconds: config.timeoutSeconds ?? 5,
    tls: Boolean(config.tls),
    token: config.token ?? "",
    username: kafkaConfigValue(config, "username"),
    webhook:
      config.webhook ??
      (type === "lark"
        ? "https://open.larksuite.com/open-apis/bot/v2/hook/xxxx"
        : "https://open.feishu.cn/open-apis/bot/v2/hook/xxxx"),
  });
}

function buildConfig() {
  if (form.sourceKind === "input") {
    if (form.type === "http")
      return { description: configForm.description, token: configForm.token };
    if (form.type === "kafka") {
      return buildKafkaConfig();
    }
    if (form.type === "s3") {
      const config: Record<string, any> = {
        credentialMode: configForm.credentialMode,
        endpoint: configForm.endpoint,
        region: configForm.region,
      };
      if (configForm.credentialMode === "static") {
        config.accessKey = configForm.accessKey;
        config.secretKey = configForm.secretKey;
        config.sessionToken = configForm.sessionToken;
      }
      return config;
    }
    if (form.type === "log") return { basePath: configForm.basePath };
    return { description: configForm.description || "后台手工触发" };
  }
  if (form.type === "http") {
    return {
      baseUrl: configForm.baseUrl,
      headers: { Authorization: configForm.authHeader },
      timeoutSeconds: configForm.timeoutSeconds,
    };
  }
  if (form.type === "kafka") {
    return buildKafkaConfig(true);
  }
  if (form.type === "feishu" || form.type === "lark") {
    return {
      messageTemplate: configForm.messageTemplate,
      secret: configForm.secret,
      webhook: configForm.webhook,
    };
  }
  if (form.type === "s3") {
    const config: Record<string, any> = {
      credentialMode: configForm.credentialMode,
      endpoint: configForm.endpoint,
      region: configForm.region,
    };
    if (configForm.credentialMode === "static") {
      config.accessKey = configForm.accessKey;
      config.secretKey = configForm.secretKey;
      config.sessionToken = configForm.sessionToken;
    }
    return config;
  }
  if (form.type === "elasticsearch" || form.type === "opensearch") {
    return {
      baseUrl: configForm.baseUrl,
      headers: { Authorization: configForm.authHeader },
      timeoutSeconds: configForm.timeoutSeconds,
    };
  }
  if (form.type === "splunk") {
    return {
      hecUrl: configForm.hecUrl,
      token: configForm.token,
      timeoutSeconds: configForm.timeoutSeconds,
    };
  }
  return { level: configForm.level };
}

function toUnifiedInput(item: DataIntegrationApi.DataSourceItem): UnifiedSourceItem {
  return {
    code: item.code,
    config: item.config,
    connectorType: item.sourceType,
    createdAt: item.createdAt,
    id: item.id,
    name: item.name,
    remark: item.remark,
    rowKey: `input-${item.id}`,
    sourceKind: "input",
    status: item.status,
  };
}

function toUnifiedOutput(item: DataIntegrationApi.OutputSourceItem): UnifiedSourceItem {
  return {
    code: item.code,
    config: item.config,
    connectorType: item.outputType,
    createdAt: item.createdAt,
    id: item.id,
    name: item.name,
    remark: item.remark,
    rowKey: `output-${item.id}`,
    sourceKind: "output",
    status: item.status,
  };
}

async function loadData() {
  loading.value = true;
  try {
    const items: UnifiedSourceItem[] = [];
    if (searchForm.sourceKind !== "output") {
      const input = await getDataIntegrationSourceListApi({
        keyword: searchForm.keyword || undefined,
        page: 1,
        pageSize: listPageSize,
        sourceType: searchForm.connectorType,
        status: searchForm.status,
      });
      items.push(...input.items.map((item) => toUnifiedInput(item)));
    }
    if (searchForm.sourceKind !== "input") {
      const output = await getDataIntegrationOutputSourceListApi({
        keyword: searchForm.keyword || undefined,
        page: 1,
        pageSize: listPageSize,
        outputType: searchForm.connectorType,
        status: searchForm.status,
      });
      items.push(...output.items.map((item) => toUnifiedOutput(item)));
    }
    dataSource.value = items.toSorted((a, b) =>
      String(b.createdAt).localeCompare(String(a.createdAt)),
    );
    pagination.total = dataSource.value.length;
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleKindChange(kind: SourceKind) {
  form.sourceKind = kind;
  form.type = kind === "input" ? "http" : "feishu";
  resetConfig(kind, form.type);
}

function handleTypeChange(type: string) {
  form.type = type;
  resetConfig(form.sourceKind, type);
}

function resetForm() {
  Object.assign(form, {
    code: "",
    id: undefined,
    name: "",
    remark: "",
    sourceKind: "input",
    status: 1,
    type: "http",
  });
  resetConfig("input", "http");
  testMessage.value = "Vogo 策略引擎测试告警";
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: UnifiedSourceItem) {
  Object.assign(form, {
    code: record.code,
    id: record.id,
    name: record.name,
    remark: record.remark,
    sourceKind: record.sourceKind,
    status: record.status,
    type: record.connectorType,
  });
  resetConfig(record.sourceKind, record.connectorType, record.config ?? {});
  editOpen.value = true;
}

async function handleSave() {
  const config = buildConfig();
  saving.value = true;
  try {
    await (form.sourceKind === "input"
      ? editDataIntegrationSourceApi({
          code: form.code,
          config,
          id: form.id,
          name: form.name,
          remark: form.remark,
          sourceType: form.type,
          status: form.status,
        })
      : editDataIntegrationOutputSourceApi({
          code: form.code,
          config,
          id: form.id,
          name: form.name,
          remark: form.remark,
          outputType: form.type,
          status: form.status,
        }));
    message.success("操作成功");
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

async function handleTest() {
  const config = buildConfig();
  if (form.sourceKind === "input") {
    const res = await testDataIntegrationSourceApi({ config, sourceType: form.type });
    if (res.success) message.success(res.message);
    else message.error(res.message);
    return;
  }
  const res = await testDataIntegrationOutputSourceApi({
    config,
    message: testMessage.value,
    outputType: form.type,
  });
  if (res.success) message.success(res.message);
  else message.error(res.message);
}

async function handleStatus(record: UnifiedSourceItem) {
  await (record.sourceKind === "input"
    ? setDataIntegrationSourceStatusApi(record.id, record.status === 1 ? 0 : 1)
    : setDataIntegrationOutputSourceStatusApi(record.id, record.status === 1 ? 0 : 1));
  message.success("操作成功");
  await loadData();
}

function handleDelete(record: UnifiedSourceItem) {
  Modal.confirm({
    content: `确定要删除数据源"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await (record.sourceKind === "input"
        ? deleteDataIntegrationSourceApi([record.id])
        : deleteDataIntegrationOutputSourceApi([record.id]));
      message.success("操作成功");
      await loadData();
    },
  });
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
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
            v-model:value="searchForm.sourceKind"
            :options="kindOptions"
            allow-clear
            placeholder="用途"
            style="width: 120px"
          />
          <a-select
            v-model:value="searchForm.connectorType"
            :options="connectorOptions"
            allow-clear
            placeholder="类型"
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
        <a-button type="primary" @click="handleAdd">新增数据源</a-button>
      </div>
      <a-alert
        class="mb-4"
        message="数据源统一管理输入连接和输出连接。新增时先选择用途；输入源供「数据清洗」消费，输出源供「数据清洗」任务投递到下游。连接参数使用可视化表单配置，敏感字段会 AES 加密存储。"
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
        row-key="rowKey"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'sourceKind'">
            <a-tag :color="record.sourceKind === 'input' ? 'blue' : 'purple'">
              {{ record.sourceKind === "input" ? "输入" : "输出" }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'connectorType'">
            <a-tag>{{ String(record.connectorType).toUpperCase() }}</a-tag>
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
      title="数据源配置"
      width="780px"
      @ok="handleSave"
    >
      <a-form :label-col="{ span: 5 }" :wrapper-col="{ span: 18 }">
        <a-form-item label="用途" required>
          <a-segmented
            v-model:value="form.sourceKind"
            :disabled="Boolean(form.id)"
            :options="kindOptions"
            @change="handleKindChange"
          />
        </a-form-item>
        <a-form-item label="名称" required><a-input v-model:value="form.name" /></a-form-item>
        <a-form-item label="编码" required><a-input v-model:value="form.code" /></a-form-item>
        <a-form-item label="类型" required>
          <a-select
            v-model:value="form.type"
            :options="formTypeOptions"
            @change="handleTypeChange"
          />
        </a-form-item>

        <template v-if="isInput && form.type === 'http'">
          <a-form-item label="接入 Token"><a-input v-model:value="configForm.token" /></a-form-item>
          <a-form-item label="说明">
            <a-input
              v-model:value="configForm.description"
              placeholder="POST /api/v1/data-integration/ingest"
            />
          </a-form-item>
        </template>
        <template v-else-if="form.type === 'kafka'">
          <a-form-item label="Brokers" required>
            <a-input
              v-model:value="configForm.brokers"
              placeholder="127.0.0.1:9092,127.0.0.1:9093"
            />
          </a-form-item>
          <a-form-item label="认证模式">
            <a-select v-model:value="configForm.authMode">
              <a-select-option value="none">无认证</a-select-option>
              <a-select-option value="plain">SASL/PLAIN</a-select-option>
              <a-select-option value="scram-sha-256">SCRAM-SHA-256</a-select-option>
              <a-select-option value="scram-sha-512">SCRAM-SHA-512</a-select-option>
              <a-select-option value="oauthbearer">OAuth Bearer</a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item v-if="kafkaAuthNeedsPassword" label="用户名">
            <a-input v-model:value="configForm.username" />
          </a-form-item>
          <a-form-item v-if="kafkaAuthNeedsPassword" label="密码">
            <a-input-password v-model:value="configForm.password" />
          </a-form-item>
          <a-form-item v-if="kafkaAuthNeedsToken" label="Token">
            <a-input-password v-model:value="configForm.token" />
          </a-form-item>
          <a-form-item label="TLS">
            <a-switch v-model:checked="configForm.tls" />
          </a-form-item>
          <template v-if="configForm.tls">
            <a-form-item label="跳过证书校验">
              <a-switch v-model:checked="configForm.insecureSkipVerify" />
            </a-form-item>
            <a-form-item label="CA 证书">
              <a-textarea
                v-model:value="configForm.caCert"
                :auto-size="{ minRows: 2, maxRows: 5 }"
              />
            </a-form-item>
            <a-form-item label="mTLS 客户端证书">
              <a-textarea
                v-model:value="configForm.clientCert"
                :auto-size="{ minRows: 2, maxRows: 5 }"
              />
            </a-form-item>
            <a-form-item label="mTLS 客户端私钥">
              <a-textarea
                v-model:value="configForm.clientKey"
                :auto-size="{ minRows: 2, maxRows: 5 }"
              />
            </a-form-item>
          </template>
          <a-form-item v-if="!isInput" label="超时秒数">
            <a-input-number v-model:value="configForm.timeoutSeconds" class="w-full" :min="1" />
          </a-form-item>
        </template>
        <template v-else-if="form.type === 's3'">
          <a-form-item label="Endpoint" required>
            <a-input v-model:value="configForm.endpoint" />
          </a-form-item>
          <a-form-item label="Region"><a-input v-model:value="configForm.region" /></a-form-item>
          <a-form-item label="凭证方式">
            <a-select v-model:value="configForm.credentialMode">
              <a-select-option value="role">云角色</a-select-option>
              <a-select-option value="static">静态 AK/SK</a-select-option>
              <a-select-option value="anonymous">匿名访问</a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item v-if="configForm.credentialMode === 'static'" label="AccessKey">
            <a-input v-model:value="configForm.accessKey" />
          </a-form-item>
          <a-form-item v-if="configForm.credentialMode === 'static'" label="SecretKey">
            <a-input-password v-model:value="configForm.secretKey" />
          </a-form-item>
          <a-form-item v-if="configForm.credentialMode === 'static'" label="SessionToken">
            <a-input-password v-model:value="configForm.sessionToken" placeholder="临时凭证可选" />
          </a-form-item>
        </template>
        <template v-else-if="isInput && form.type === 'log'">
          <a-form-item label="日志目录" required>
            <a-input v-model:value="configForm.basePath" />
          </a-form-item>
        </template>
        <template v-else-if="!isInput && form.type === 'http'">
          <a-form-item label="Base URL" required>
            <a-input v-model:value="configForm.baseUrl" />
          </a-form-item>
          <a-form-item label="Authorization">
            <a-input v-model:value="configForm.authHeader" />
          </a-form-item>
          <a-form-item label="超时秒数">
            <a-input-number v-model:value="configForm.timeoutSeconds" class="w-full" :min="1" />
          </a-form-item>
        </template>
        <template v-else-if="!isInput && (form.type === 'feishu' || form.type === 'lark')">
          <a-form-item label="Webhook" required>
            <a-input v-model:value="configForm.webhook" />
          </a-form-item>
          <a-form-item label="签名密钥">
            <a-input-password v-model:value="configForm.secret" />
          </a-form-item>
          <a-form-item label="消息模板">
            <a-textarea
              v-model:value="configForm.messageTemplate"
              :auto-size="{ minRows: 2, maxRows: 4 }"
            />
          </a-form-item>
        </template>
        <template v-else-if="!isInput && form.type === 'log'">
          <a-form-item label="日志等级">
            <a-select v-model:value="configForm.level">
              <a-select-option value="debug">debug</a-select-option>
              <a-select-option value="info">info</a-select-option>
              <a-select-option value="warning">warning</a-select-option>
              <a-select-option value="error">error</a-select-option>
            </a-select>
          </a-form-item>
        </template>
        <template
          v-else-if="!isInput && (form.type === 'elasticsearch' || form.type === 'opensearch')"
        >
          <a-form-item label="Base URL" required>
            <a-input v-model:value="configForm.baseUrl" />
          </a-form-item>
          <a-form-item label="Authorization">
            <a-input v-model:value="configForm.authHeader" />
          </a-form-item>
          <a-form-item label="超时秒数">
            <a-input-number v-model:value="configForm.timeoutSeconds" class="w-full" :min="1" />
          </a-form-item>
        </template>
        <template v-else-if="!isInput && form.type === 'splunk'">
          <a-form-item label="HEC URL" required>
            <a-input v-model:value="configForm.hecUrl" />
          </a-form-item>
          <a-form-item label="HEC Token" required>
            <a-input-password v-model:value="configForm.token" />
          </a-form-item>
          <a-form-item label="超时秒数">
            <a-input-number v-model:value="configForm.timeoutSeconds" class="w-full" :min="1" />
          </a-form-item>
        </template>
        <template v-else>
          <a-form-item label="说明"><a-input v-model:value="configForm.description" /></a-form-item>
        </template>

        <a-form-item v-if="!isInput" label="测试消息">
          <a-input v-model:value="testMessage" />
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
