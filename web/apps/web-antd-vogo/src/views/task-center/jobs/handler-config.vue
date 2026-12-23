<script lang="ts" setup>
import type { HandlerConfigResult } from '../shared';

import type { HandlerType, JobCenterApi } from '#/api/job-center';

import { computed, ref, watch } from 'vue';

import { getTaskEnvironmentScriptsApi } from '#/api/job-center';
import { $t } from '#/locales';

import { isScriptHandler, MAX_JOB_SECRET_PARAMS } from '../shared';

/**
 * 任务的执行配置：Python、Go 任务从运行环境里 Agent 报上来的内置脚本中选一个，再按脚本说明填参数；
 * HTTP 任务填地址、方法、请求头和请求体。文字类参数和请求头可以逐个勾选「加密」：加密的值单独加密存储，
 * 执行记录不保存，页面只显示「已设置」。
 */
defineOptions({ name: 'TaskJobHandlerConfig' });

const props = defineProps<{
  environmentId: string;
  handlerType: HandlerType;
  /** 已保存的不加密配置。 */
  initialParams: Record<string, unknown>;
  /** 已保存值的加密参数名。 */
  savedSecrets: string[];
}>();

interface FieldState {
  encrypted: boolean;
  /** 已保存过加密值、这次不改时为 true。 */
  keepSaved: boolean;
  value: unknown;
}

interface HeaderRow extends FieldState {
  name: string;
}

const httpMethods = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD'];

const scripts = ref<JobCenterApi.Script[]>([]);
const scriptsLoading = ref(false);
const scriptName = ref('');
const fields = ref<Record<string, FieldState>>({});
const url = ref('');
const method = ref('GET');
const body = ref('');
const headers = ref<HeaderRow[]>([]);

const scriptSelected = computed(() => isScriptHandler(props.handlerType));
const availableScripts = computed(() =>
  scripts.value.filter((item) => item.type === props.handlerType),
);
const scriptOptions = computed(() =>
  availableScripts.value.map((item) => ({
    label: item.description ? `${item.name} — ${item.description}` : item.name,
    value: item.name,
  })),
);
const selectedScript = computed(() =>
  availableScripts.value.find((item) => item.name === scriptName.value),
);

/**
 * 加密参数发往的地方：运行环境，加上脚本名和全部不加密的参数，或请求地址的协议和主机。和服务端一样，去向变了已保存的值
 * 不再沿用（服务端还比较 Agent 标签选择器）。
 */
function destination(script: string, plain: Record<string, unknown>, address: string) {
  if (scriptSelected.value) {
    const params = Object.keys(plain)
      .toSorted()
      .map((name) => [name, plain[name]]);
    return JSON.stringify([props.environmentId, script, params]);
  }
  try {
    const target = new URL(address.trim());
    return JSON.stringify([
      props.environmentId,
      `${target.protocol}//${target.host}`.toLowerCase(),
    ]);
  } catch {
    return JSON.stringify([props.environmentId, '']);
  }
}
function plainFieldValues() {
  const values: Record<string, unknown> = {};
  for (const [name, state] of Object.entries(fields.value)) {
    if (!state.encrypted && !isBlank(state.value)) values[name] = state.value;
  }
  return values;
}
const savedDestination = ref('');
const destinationChanged = computed(
  () => destination(scriptName.value, plainFieldValues(), url.value) !== savedDestination.value,
);

function initialObject(key: string): Record<string, unknown> {
  const value = props.initialParams[key];
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

function reset() {
  const saved = new Set(props.savedSecrets);
  if (scriptSelected.value) {
    scriptName.value =
      typeof props.initialParams.script === 'string' ? props.initialParams.script : '';
    const values = initialObject('params');
    const next: Record<string, FieldState> = {};
    for (const [name, value] of Object.entries(values)) {
      next[name] = { encrypted: false, keepSaved: false, value };
    }
    for (const name of saved) {
      next[name] = { encrypted: true, keepSaved: true, value: '' };
    }
    fields.value = next;
    savedDestination.value = destination(scriptName.value, values, '');
    return;
  }
  url.value = typeof props.initialParams.url === 'string' ? props.initialParams.url : '';
  method.value =
    typeof props.initialParams.method === 'string' ? props.initialParams.method : 'GET';
  body.value = typeof props.initialParams.body === 'string' ? props.initialParams.body : '';
  headers.value = [
    ...Object.entries(initialObject('headers')).map(([name, value]) => ({
      encrypted: false,
      keepSaved: false,
      name,
      value: String(value ?? ''),
    })),
    ...[...saved].map((name) => ({ encrypted: true, keepSaved: true, name, value: '' })),
  ];
  savedDestination.value = destination('', {}, url.value);
}

/** 沿用已保存的加密值：只有保存过、这次没改，并且去向没变时才行。 */
function keepsSaved(state: FieldState) {
  return state.keepSaved && !destinationChanged.value;
}

async function loadScripts() {
  if (!scriptSelected.value || !props.environmentId) {
    scripts.value = [];
    return;
  }
  scriptsLoading.value = true;
  try {
    const data = await getTaskEnvironmentScriptsApi(props.environmentId);
    scripts.value = data.items;
  } finally {
    scriptsLoading.value = false;
  }
}

watch(
  () => [props.handlerType, props.initialParams, props.savedSecrets] as const,
  () => reset(),
  { immediate: true },
);
watch(
  () => [props.handlerType, props.environmentId] as const,
  () => loadScripts(),
  { immediate: true },
);

// 选中的脚本的每个参数都要有填写状态；在这里补齐，模板里只读取。
watch(
  selectedScript,
  (script) => {
    for (const param of script?.params ?? []) {
      fields.value[param.name] ??= { encrypted: false, keepSaved: false, value: undefined };
    }
  },
  { immediate: true },
);

const emptyField: FieldState = { encrypted: false, keepSaved: false, value: undefined };

function field(name: string): FieldState {
  return fields.value[name] ?? emptyField;
}

function toggleEncrypted(state: FieldState, encrypted: boolean) {
  state.encrypted = encrypted;
  state.keepSaved = false;
  state.value = '';
}

function addHeader() {
  headers.value.push({ encrypted: false, keepSaved: false, name: '', value: '' });
}

function removeHeader(index: number) {
  headers.value.splice(index, 1);
}

function isBlank(value: unknown) {
  return value === undefined || value === null || value === '';
}

/** 按当前填写得出要保存的配置；不完整时返回提示文字。 */
function collect(): HandlerConfigResult | { error: string } {
  const secretParams: JobCenterApi.SecretParam[] = [];
  const addSecret = (name: string, state: FieldState) => {
    if (keepsSaved(state)) {
      secretParams.push({ name });
      return true;
    }
    if (isBlank(state.value)) return false;
    secretParams.push({ name, value: String(state.value) });
    return true;
  };
  if (scriptSelected.value) {
    const script = selectedScript.value;
    if (!script) return { error: $t('task-center.validation.script') };
    const params: Record<string, unknown> = {};
    for (const param of script.params) {
      const state = field(param.name);
      if (param.type === 'string' && state.encrypted) {
        if (!addSecret(param.name, state)) {
          return { error: $t('task-center.validation.secretValue', { name: param.name }) };
        }
        continue;
      }
      if (isBlank(state.value)) {
        if (param.required) {
          return { error: $t('task-center.validation.scriptParamRequired', { name: param.name }) };
        }
        continue;
      }
      params[param.name] = state.value;
    }
    return { handlerParams: { params, script: script.name }, secretParams };
  }
  if (!url.value.trim()) return { error: $t('task-center.validation.httpUrl') };
  const plainHeaders: Record<string, string> = {};
  for (const row of headers.value) {
    const name = row.name.trim();
    if (!name) continue;
    if (row.encrypted) {
      if (!addSecret(name, row)) {
        return { error: $t('task-center.validation.secretValue', { name }) };
      }
      continue;
    }
    plainHeaders[name] = String(row.value ?? '');
  }
  if (secretParams.length > MAX_JOB_SECRET_PARAMS) {
    return { error: $t('task-center.validation.secretLimit', { max: MAX_JOB_SECRET_PARAMS }) };
  }
  return {
    handlerParams: {
      body: body.value,
      headers: plainHeaders,
      method: method.value,
      url: url.value.trim(),
    },
    secretParams,
  };
}

defineExpose({ collect });
</script>

<template>
  <template v-if="scriptSelected">
    <a-form-item :label="$t('task-center.jobs.script')" data-field="handlerParams">
      <a-select
        v-model:value="scriptName"
        :loading="scriptsLoading"
        :not-found-content="$t('task-center.jobs.noScripts')"
        option-filter-prop="label"
        :options="scriptOptions"
        :placeholder="$t('task-center.jobs.scriptPlaceholder')"
        show-search
      />
      <div v-if="selectedScript" class="text-xs text-muted-foreground">
        {{ $t('task-center.jobs.scriptAgents', { count: selectedScript.agentCount }) }}
      </div>
    </a-form-item>
    <template v-if="selectedScript">
      <a-form-item
        v-for="param in selectedScript.params"
        class="field-wide"
        :key="param.name"
        :extra="param.description"
        :label="param.name"
        :required="param.required"
      >
        <div class="flex flex-wrap items-center gap-2">
          <template v-if="param.type === 'string' && field(param.name).encrypted">
            <template v-if="keepsSaved(field(param.name))">
              <a-tag color="green">{{ $t('task-center.jobs.secretSaved') }}</a-tag>
              <a-button size="small" type="link" @click="field(param.name).keepSaved = false">
                {{ $t('task-center.jobs.secretReplace') }}
              </a-button>
            </template>
            <a-input-password
              v-else
              v-model:value="field(param.name).value as string"
              :maxlength="param.maxLength || undefined"
              autocomplete="new-password"
            />
          </template>
          <a-select
            v-else-if="param.type === 'string' && param.enum?.length"
            v-model:value="field(param.name).value as string"
            :options="param.enum.map((value) => ({ label: value, value }))"
            allow-clear
            class="w-full"
          />
          <a-input
            v-else-if="param.type === 'string'"
            v-model:value="field(param.name).value as string"
            :maxlength="param.maxLength || undefined"
          />
          <a-input-number
            v-else-if="param.type === 'integer' || param.type === 'number'"
            v-model:value="field(param.name).value as number"
            :max="param.max ?? undefined"
            :min="param.min ?? undefined"
            :precision="param.type === 'integer' ? 0 : undefined"
            class="w-full"
          />
          <a-switch v-else v-model:checked="field(param.name).value as boolean" />
          <a-checkbox
            v-if="param.type === 'string'"
            class="shrink-0 whitespace-nowrap"
            :checked="field(param.name).encrypted"
            @update:checked="(checked: boolean) => toggleEncrypted(field(param.name), checked)"
          >
            {{ $t('task-center.jobs.encrypt') }}
          </a-checkbox>
        </div>
      </a-form-item>
      <a-form-item v-if="selectedScript.params.length === 0" class="field-wide">
        <span class="text-muted-foreground">{{ $t('task-center.jobs.noScriptParams') }}</span>
      </a-form-item>
    </template>
    <a-form-item class="field-wide">
      <span class="text-xs text-muted-foreground">{{ $t('task-center.jobs.encryptHint') }}</span>
      <div v-if="savedSecrets.length > 0 && destinationChanged" class="text-xs text-orange-500">
        {{ $t('task-center.jobs.secretReenter') }}
      </div>
    </a-form-item>
  </template>

  <template v-else>
    <a-form-item :label="$t('task-center.jobs.httpUrl')" data-field="handlerParams" required>
      <a-input v-model:value="url" placeholder="https://" />
      <div v-if="savedSecrets.length > 0 && destinationChanged" class="text-xs text-orange-500">
        {{ $t('task-center.jobs.secretReenter') }}
      </div>
    </a-form-item>
    <a-form-item :label="$t('task-center.jobs.httpMethod')">
      <a-select
        v-model:value="method"
        :options="httpMethods.map((value) => ({ label: value, value }))"
      />
    </a-form-item>
    <a-form-item
      :extra="$t('task-center.jobs.encryptHint')"
      class="field-wide"
      :label="$t('task-center.jobs.httpHeaders')"
    >
      <div class="w-full space-y-2">
        <div v-for="(row, index) in headers" :key="index" class="flex flex-wrap items-center gap-2">
          <a-input
            v-model:value="row.name"
            :placeholder="$t('task-center.jobs.httpHeaderName')"
            style="width: 200px"
          />
          <template v-if="row.encrypted && keepsSaved(row)">
            <a-tag color="green">{{ $t('task-center.jobs.secretSaved') }}</a-tag>
            <a-button size="small" type="link" @click="row.keepSaved = false">
              {{ $t('task-center.jobs.secretReplace') }}
            </a-button>
          </template>
          <a-input-password
            v-else-if="row.encrypted"
            v-model:value="row.value as string"
            :placeholder="$t('task-center.jobs.httpHeaderValue')"
            autocomplete="new-password"
          />
          <a-input
            v-else
            v-model:value="row.value as string"
            :placeholder="$t('task-center.jobs.httpHeaderValue')"
          />
          <a-checkbox
            :checked="row.encrypted"
            class="shrink-0 whitespace-nowrap"
            @update:checked="(checked: boolean) => toggleEncrypted(row, checked)"
          >
            {{ $t('task-center.jobs.encrypt') }}
          </a-checkbox>
          <a-button danger type="link" @click="removeHeader(index)">
            {{ $t('task-center.jobs.removeHeader') }}
          </a-button>
        </div>
        <a-button type="dashed" @click="addHeader">{{ $t('task-center.jobs.addHeader') }}</a-button>
      </div>
    </a-form-item>
    <a-form-item class="field-wide" :label="$t('task-center.jobs.httpBody')">
      <a-textarea v-model:value="body" :rows="4" />
    </a-form-item>
  </template>
</template>
