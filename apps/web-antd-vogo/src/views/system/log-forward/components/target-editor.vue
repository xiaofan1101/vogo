<script lang="ts" setup>
import type { FormInstance } from 'ant-design-vue';

import type { LogForwardApi } from '#/api/monitor/log-forward';

import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import { createLogForwardApi, updateLogForwardApi } from '#/api/monitor/log-forward';
import { getTenantListApi } from '#/api/tenant/tenant';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

import {
  DEFAULT_ES_INDEX,
  ES_AUTH_MODES,
  kindLabel,
  LOG_FORWARD_KINDS,
  LOG_FORWARD_LOG_TYPES,
  logTypeLabel,
  PLATFORM_TENANT_SCOPES,
  SASL_MECHANISMS,
  scopeLabel,
} from '../options';

defineOptions({ name: 'LogForwardTargetEditor' });

const props = defineProps<{ isPlatform: boolean; target?: LogForwardApi.Target }>();
const emit = defineEmits<{ saved: [] }>();
const visible = defineModel<boolean>('open', { default: false });

interface EditorForm {
  authMode: LogForwardApi.AuthMode;
  brokersText: string;
  enabled: boolean;
  headerName: string;
  includeBodies: boolean;
  index: string;
  kind: LogForwardApi.Kind;
  logTypes: LogForwardApi.LogType[];
  name: string;
  saslMechanism: LogForwardApi.SaslMechanism;
  scopeTenantIds: string[];
  secret: string;
  sourceType: string;
  tenantScope: LogForwardApi.TenantScope;
  tls: boolean;
  topic: string;
  url: string;
  username: string;
}

const NAME_MAX_LENGTH = 64;
const TENANT_PAGE_SIZE = 100;
const TENANT_SEARCH_DELAY_MS = 300;
const BROKER_PATTERN = /^(?:\[[^\]\s]+\]|[^\s:[\]]+):\d{1,5}$/;
const HEADER_NAME_PATTERN = /^[A-Za-z0-9-]{1,64}$/;
const URL_EXAMPLES: Record<LogForwardApi.Kind, string> = {
  elasticsearch: 'https://es.example.com:9200',
  http: 'https://logs.example.com/ingest',
  kafka: '',
  splunk: 'https://splunk.example.com:8088/services/collector/event',
};

const t = (key: string, params?: Record<string, unknown>) =>
  params ? $t(`operations.logForward.${key}`, params) : $t(`operations.logForward.${key}`);

const saving = ref(false);
const formRef = ref<FormInstance>();
const editing = ref<LogForwardApi.Target>();
const form = reactive<EditorForm>(emptyForm());

const { hasAccessByCodes } = useAccess();
const canListTenants = computed(() => hasAccessByCodes(['tenant:list']));
const tenantNames = ref(new Map<string, string>());
const tenantResults = ref<string[]>([]);
const tenantLoading = ref(false);
let tenantSearchVersion = 0;
let tenantSearchTimer: ReturnType<typeof setTimeout> | undefined;

const kindOptions = computed(() =>
  LOG_FORWARD_KINDS.map((kind) => ({ label: kindLabel(kind), value: kind })),
);
// 服务运行日志只能由平台目标外发。
const logTypeOptions = computed(() =>
  LOG_FORWARD_LOG_TYPES.filter((type) => props.isPlatform || type !== 'runtime').map((type) => ({
    label: logTypeLabel(type),
    value: type,
  })),
);
const saslOptions = computed(() =>
  SASL_MECHANISMS.map((value) => ({ label: value || t('saslNone'), value })),
);
const authModeOptions = computed(() =>
  ES_AUTH_MODES.map((value) => ({ label: t(`authModes.${value}`), value })),
);
const needsScopeTenants = computed(
  () => props.isPlatform && ['exclude', 'include'].includes(form.tenantScope),
);
const tenantOptions = computed(() =>
  [...new Set([...form.scopeTenantIds, ...tenantResults.value])].map((id) => {
    const name = tenantNames.value.get(id);
    return { label: name ? `${name} (${id})` : id, value: id };
  }),
);
const needsUsername = computed(
  () =>
    (form.kind === 'kafka' && form.saslMechanism !== '') ||
    (form.kind === 'elasticsearch' && form.authMode === 'basic'),
);
const needsSecret = computed(() => {
  switch (form.kind) {
    case 'elasticsearch': {
      return form.authMode === 'apikey' || form.authMode === 'basic';
    }
    case 'http': {
      return form.headerName.trim() !== '';
    }
    case 'kafka': {
      return form.saslMechanism !== '';
    }
    default: {
      return true;
    }
  }
});
// 已保存过密钥、且密钥的去向没变时，留空表示沿用。改了类型、地址、broker 或认证方式，
// 旧密钥会发到新的地方，要重新填写（后端同样校验）。
const canKeepSecret = computed(() => {
  const saved = editing.value;
  if (!saved?.secretSet || saved.kind !== form.kind) return false;
  const next = buildSettings();
  return (
    saved.settings.url === next.url &&
    saved.settings.brokers.join(',') === next.brokers.join(',') &&
    saved.settings.authMode === next.authMode &&
    saved.settings.headerName === next.headerName &&
    saved.settings.saslMechanism === next.saslMechanism
  );
});
const urlLabel = computed(() => t(`urlLabels.${form.kind}`));

const nameRules = [
  { message: t('nameRequired'), required: true, whitespace: true },
  { max: NAME_MAX_LENGTH, message: t('nameTooLong', { max: NAME_MAX_LENGTH }) },
];
const logTypeRules = [
  { message: t('logTypesRequired'), min: 1, required: true, type: 'array' as const },
];
const scopeTenantRules = [
  { message: t('scopeTenantsRequired'), min: 1, required: true, type: 'array' as const },
];
const topicRules = [{ message: t('topicRequired'), required: true, whitespace: true }];
const usernameRules = [{ message: t('usernameRequired'), required: true, whitespace: true }];
const indexRules = [{ message: t('indexRequired'), required: true, whitespace: true }];
const headerNameRules = [{ message: t('headerNameInvalid'), pattern: HEADER_NAME_PATTERN }];
// required 写在规则里：表单项再加 required 属性会多出一条默认的必填提示。
const brokerRules = [{ required: true, validator: validateBrokers }];
const urlRules = [{ required: true, validator: validateUrl }];
const secretRules = computed(() => [{ required: !canKeepSecret.value, validator: validateSecret }]);

function emptyForm(): EditorForm {
  return {
    authMode: 'none',
    brokersText: '',
    enabled: true,
    headerName: '',
    includeBodies: true,
    index: '',
    kind: 'kafka',
    logTypes: [],
    name: '',
    saslMechanism: '',
    scopeTenantIds: [],
    secret: '',
    sourceType: '',
    tenantScope: props.isPlatform ? 'platform' : 'own',
    // 租户的目标必须用加密连接，Kafka 固定开启 TLS。
    tls: !props.isPlatform,
    topic: '',
    url: '',
    username: '',
  };
}

function formFromTarget(target: LogForwardApi.Target): EditorForm {
  const { settings } = target;
  return {
    ...emptyForm(),
    authMode: settings.authMode || 'none',
    brokersText: settings.brokers.join('\n'),
    enabled: target.enabled,
    headerName: settings.headerName,
    includeBodies: target.includeBodies,
    index: settings.index,
    kind: target.kind,
    logTypes: [...target.logTypes],
    name: target.name,
    saslMechanism: settings.saslMechanism,
    scopeTenantIds: [...target.scopeTenantIds],
    sourceType: settings.sourceType,
    tenantScope: props.isPlatform ? target.tenantScope : 'own',
    tls: props.isPlatform ? settings.tls : true,
    topic: settings.topic,
    url: settings.url,
    username: settings.username,
  };
}

function parseBrokers(text: string): string[] {
  return text
    .split(/[\n,]/)
    .map((broker) => broker.trim())
    .filter(Boolean);
}

function validateBrokers(_rule: unknown, value: string) {
  const brokers = parseBrokers(value ?? '');
  if (brokers.length === 0) return Promise.reject(new Error(t('brokersRequired')));
  if (!brokers.every((broker) => BROKER_PATTERN.test(broker))) {
    return Promise.reject(new Error(t('brokerInvalid')));
  }
  return Promise.resolve();
}

function validateUrl(_rule: unknown, value: string) {
  const text = (value ?? '').trim();
  if (!text) return Promise.reject(new Error(t('urlRequired')));
  const protocols = props.isPlatform ? ['http:', 'https:'] : ['https:'];
  const invalid = new Error(props.isPlatform ? t('urlInvalid') : t('urlHttpsRequired'));
  try {
    const parsed = new URL(text);
    const isValid =
      protocols.includes(parsed.protocol) &&
      Boolean(parsed.host) &&
      !parsed.username &&
      !parsed.password;
    return isValid ? Promise.resolve() : Promise.reject(invalid);
  } catch {
    return Promise.reject(invalid);
  }
}

function validateSecret(_rule: unknown, value: string) {
  return value || canKeepSecret.value
    ? Promise.resolve()
    : Promise.reject(new Error(t('secretRequired', { label: t(`secretLabels.${form.kind}`) })));
}

// 换类型时 Elasticsearch 补上默认索引名；换成 Splunk 时去掉这个只对 Elasticsearch 有意义的默认值。
function handleKindChange() {
  if (form.kind === 'elasticsearch' && !form.index.trim()) {
    form.index = DEFAULT_ES_INDEX;
  } else if (form.kind === 'splunk' && form.index === DEFAULT_ES_INDEX) {
    form.index = '';
  }
}

async function searchTenants(keyword = '') {
  if (!canListTenants.value) return;
  const version = ++tenantSearchVersion;
  tenantLoading.value = true;
  try {
    const data = await getTenantListApi({
      name: keyword.trim() || undefined,
      page: 1,
      pageSize: TENANT_PAGE_SIZE,
    });
    if (version !== tenantSearchVersion) return;
    tenantNames.value = new Map([
      ...tenantNames.value,
      ...data.items.map((tenant) => [tenant.id, tenant.name] as const),
    ]);
    tenantResults.value = data.items.map((tenant) => tenant.id);
  } catch {
    // 请求层已提示错误；下拉框保留已选的租户。
  } finally {
    if (version === tenantSearchVersion) tenantLoading.value = false;
  }
}

function handleTenantSearch(keyword: string) {
  clearTimeout(tenantSearchTimer);
  tenantSearchTimer = setTimeout(() => void searchTenants(keyword), TENANT_SEARCH_DELAY_MS);
}

function ensureTenantOptions() {
  if (needsScopeTenants.value && tenantResults.value.length === 0) void searchTenants();
}

function buildSettings(): LogForwardApi.Settings {
  const empty: LogForwardApi.Settings = {
    authMode: '',
    brokers: [],
    headerName: '',
    index: '',
    saslMechanism: '',
    sourceType: '',
    tls: false,
    topic: '',
    url: '',
    username: '',
  };
  const url = form.url.trim();
  const username = needsUsername.value ? form.username.trim() : '';
  switch (form.kind) {
    case 'elasticsearch': {
      return { ...empty, authMode: form.authMode, index: form.index.trim(), url, username };
    }
    case 'http': {
      return { ...empty, headerName: form.headerName.trim(), url };
    }
    case 'kafka': {
      return {
        ...empty,
        brokers: parseBrokers(form.brokersText),
        saslMechanism: form.saslMechanism,
        tls: form.tls,
        topic: form.topic.trim(),
        username,
      };
    }
    default: {
      return { ...empty, index: form.index.trim(), sourceType: form.sourceType.trim(), url };
    }
  }
}

function buildSaveParams(): LogForwardApi.SaveParams {
  // 用不到密钥时（如 Elasticsearch 不认证）不再保留旧密钥。
  const secret = needsSecret.value ? form.secret : '';
  return {
    enabled: form.enabled,
    id: editing.value?.id,
    includeBodies: form.includeBodies,
    keepSecret: needsSecret.value && !secret && canKeepSecret.value,
    kind: form.kind,
    logTypes: LOG_FORWARD_LOG_TYPES.filter((type) => form.logTypes.includes(type)),
    name: form.name.trim(),
    scopeTenantIds: needsScopeTenants.value ? [...form.scopeTenantIds] : [],
    secret,
    settings: buildSettings(),
    tenantScope: props.isPlatform ? form.tenantScope : 'own',
  };
}

async function save() {
  if (!(await validateEditorForm(formRef.value))) return;
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = buildSaveParams();
    await (recordId
      ? updateLogForwardApi({ ...writeFields, id: recordId })
      : createLogForwardApi(writeFields));
    message.success($t('operations.common.operationSuccess'));
    visible.value = false;
    emit('saved');
  } finally {
    saving.value = false;
  }
}

watch(visible, async (value) => {
  if (!value) return;
  const target = props.target;
  editing.value = target;
  Object.assign(form, target ? formFromTarget(target) : emptyForm());
  ensureTenantOptions();
  await nextTick();
  formRef.value?.clearValidate();
});

onBeforeUnmount(() => {
  clearTimeout(tenantSearchTimer);
  tenantSearchVersion++;
});
</script>

<template>
  <FormDrawer
    v-model:open="visible"
    :confirm-loading="saving"
    :title="editing ? t('edit') : t('add')"
    @ok="save"
    icon="lucide:send"
  >
    <a-alert
      v-if="!isPlatform"
      class="mb-4"
      data-test="log-forward-tenant-hint"
      :message="t('tenantAddressHint')"
      show-icon
      type="info"
    />
    <a-form layout="vertical" ref="formRef" scroll-to-first-error :model="form">
      <FormSection :title="$t('formLayout.basic')" icon="lucide:sliders-horizontal">
        <a-form-item :label="t('name')" name="name" :rules="nameRules">
          <a-input v-model:value="form.name" :maxlength="NAME_MAX_LENGTH" />
        </a-form-item>
        <a-form-item :label="t('kind')" name="kind" required>
          <a-select v-model:value="form.kind" :options="kindOptions" @change="handleKindChange" />
        </a-form-item>
        <a-form-item
          class="field-wide"
          :label="t('logTypesLabel')"
          name="logTypes"
          :rules="logTypeRules"
        >
          <a-checkbox-group
            v-model:value="form.logTypes"
            data-test="log-forward-log-types"
            :options="logTypeOptions"
          />
        </a-form-item>
        <template v-if="isPlatform">
          <a-form-item
            data-test="log-forward-scope"
            :extra="t('scopeNoticeHint')"
            :label="t('tenantScope')"
            name="tenantScope"
            required
          >
            <a-radio-group
              v-model:value="form.tenantScope"
              class="flex flex-col gap-2"
              @change="ensureTenantOptions"
            >
              <a-radio v-for="scope in PLATFORM_TENANT_SCOPES" :key="scope" :value="scope">
                {{ scopeLabel(scope) }}
              </a-radio>
            </a-radio-group>
          </a-form-item>
          <a-form-item
            class="field-wide"
            v-if="needsScopeTenants"
            :label="t('scopeTenants')"
            name="scopeTenantIds"
            :rules="scopeTenantRules"
          >
            <a-select
              v-model:value="form.scopeTenantIds"
              :filter-option="false"
              :loading="tenantLoading"
              :mode="canListTenants ? 'multiple' : 'tags'"
              :options="tenantOptions"
              :placeholder="
                canListTenants ? t('scopeTenantsPlaceholder') : t('scopeTenantIdsPlaceholder')
              "
              show-search
              @search="handleTenantSearch"
            />
          </a-form-item>
        </template>
      </FormSection>
      <FormSection :title="$t('formLayout.connection')" icon="lucide:cable">
        <template v-if="form.kind === 'kafka'">
          <a-form-item
            class="field-wide"
            :label="t('brokers')"
            name="brokersText"
            :rules="brokerRules"
          >
            <a-textarea
              v-model:value="form.brokersText"
              :auto-size="{ minRows: 2, maxRows: 6 }"
              :placeholder="t('brokersPlaceholder')"
            />
          </a-form-item>
          <a-form-item :label="t('topic')" name="topic" :rules="topicRules">
            <a-input v-model:value="form.topic" :maxlength="249" />
          </a-form-item>
          <a-form-item :label="t('saslMechanism')" name="saslMechanism">
            <a-select v-model:value="form.saslMechanism" :options="saslOptions" />
          </a-form-item>
          <a-form-item :extra="isPlatform ? '' : t('tlsRequired')" :label="t('tls')" name="tls">
            <a-switch v-model:checked="form.tls" :disabled="!isPlatform" />
          </a-form-item>
        </template>
        <template v-else>
          <a-form-item class="field-wide" :label="urlLabel" name="url" :rules="urlRules">
            <a-input
              v-model:value="form.url"
              data-test="log-forward-url"
              :maxlength="512"
              :placeholder="URL_EXAMPLES[form.kind]"
            />
          </a-form-item>
          <template v-if="form.kind === 'elasticsearch'">
            <a-form-item
              :extra="t('indexHint', { pattern: '{yyyy.MM.dd}' })"
              :label="t('index')"
              name="index"
              :rules="indexRules"
            >
              <a-input v-model:value="form.index" :maxlength="128" />
            </a-form-item>
            <a-form-item :label="t('authMode')" name="authMode">
              <a-select v-model:value="form.authMode" :options="authModeOptions" />
            </a-form-item>
          </template>
          <template v-else-if="form.kind === 'splunk'">
            <a-form-item :label="t('splunkIndex')" name="index">
              <a-input v-model:value="form.index" :maxlength="128" :placeholder="t('optional')" />
            </a-form-item>
            <a-form-item :label="t('sourceType')" name="sourceType">
              <a-input
                v-model:value="form.sourceType"
                :maxlength="128"
                :placeholder="t('optional')"
              />
            </a-form-item>
          </template>
          <a-form-item
            v-else
            :extra="t('headerNameHint')"
            :label="t('headerName')"
            name="headerName"
            :rules="headerNameRules"
          >
            <a-input v-model:value="form.headerName" :maxlength="64" placeholder="Authorization" />
          </a-form-item>
        </template>

        <a-form-item
          v-if="needsUsername"
          :label="t('username')"
          name="username"
          :rules="usernameRules"
        >
          <a-input v-model:value="form.username" autocomplete="off" :maxlength="128" />
        </a-form-item>
        <a-form-item
          v-if="needsSecret"
          :label="t(`secretLabels.${form.kind}`)"
          name="secret"
          :rules="secretRules"
        >
          <a-input-password
            v-model:value="form.secret"
            autocomplete="new-password"
            data-test="log-forward-secret"
            :maxlength="4096"
            :placeholder="canKeepSecret ? t('secretKept') : ''"
          />
        </a-form-item>
      </FormSection>
      <FormSection :title="$t('formLayout.settings')" icon="lucide:settings">
        <a-form-item
          class="field-wide"
          :extra="t('includeBodiesHint')"
          :label="t('content')"
          name="includeBodies"
        >
          <a-checkbox v-model:checked="form.includeBodies">{{ t('includeBodies') }}</a-checkbox>
        </a-form-item>
        <a-form-item :label="$t('operations.common.status')" name="enabled">
          <a-switch
            v-model:checked="form.enabled"
            :checked-children="$t('operations.common.enabled')"
            :un-checked-children="$t('operations.common.disabled')"
          />
        </a-form-item>
      </FormSection>
    </a-form>
  </FormDrawer>
</template>
