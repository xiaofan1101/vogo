<script lang="ts" setup>
import type { HandlerConfigResult } from '../shared';

import type { HandlerType, JobCenterApi, ScheduleType } from '#/api/job-center';

import { computed, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { getCurrentTimezone } from '@vben/utils';

import { message } from 'ant-design-vue';

import {
  createJobApi,
  getJobDetailApi,
  matchJobAgentsApi,
  previewJobCronApi,
  updateJobApi,
} from '#/api/job-center';
import CronExpressionInput from '#/components/cron-expression-input.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

import {
  isScriptHandler,
  MAX_AGENT_LABEL_KEY_BYTES,
  MAX_AGENT_LABEL_VALUE_BYTES,
  MAX_JOB_AGENT_SELECTOR_PAIRS,
  MAX_JOB_CODE_LENGTH,
  MAX_JOB_CRON_LENGTH,
  MAX_JOB_DEPENDENCIES,
  MAX_JOB_DESCRIPTION_LENGTH,
  MAX_JOB_NAME_LENGTH,
  MAX_JOB_SHARD_COUNT,
  MAX_JOB_TIMEZONE_LENGTH,
  MIN_SCHEDULE_INTERVAL_SECONDS,
  SCRIPT_HANDLER_TYPES,
} from '../shared';
import HandlerConfig from './handler-config.vue';

defineOptions({ name: 'TaskJobEditorDrawer' });

const props = defineProps<{
  environments: JobCenterApi.TaskEnvironmentOption[];
  job?: JobCenterApi.Job;
  jobs: JobCenterApi.JobOption[];
}>();

const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
const { hasAccessByCodes } = useAccess();
const canManageScripts = computed(() => hasAccessByCodes(['job-center:job:script']));

const activeTab = ref('basic');
const formRef = ref();
const loading = ref(false);
const saving = ref(false);
const errorMessage = ref('');
const dependencies = ref<JobCenterApi.JobDependency[]>([]);
const agentSelectorText = ref('{}');
const handlerConfigRef = ref<{ collect: () => HandlerConfigResult | { error: string } }>();
/** 已保存的执行配置，交给执行配置表单回填；切换任务类型后不再沿用。 */
const savedHandler = ref<{ params: Record<string, unknown>; secrets: string[]; type: HandlerType }>(
  {
    params: {},
    secrets: [],
    type: 'http',
  },
);
const handlerInitialParams = computed(() =>
  savedHandler.value.type === formState.value.handlerType ? savedHandler.value.params : {},
);
const handlerSavedSecrets = computed(() =>
  savedHandler.value.type === formState.value.handlerType ? savedHandler.value.secrets : [],
);

function defaultForm(): JobCenterApi.JobSaveParams {
  return {
    agentSelector: {},
    apiTriggerEnabled: false,
    blockStrategy: 'serial',
    code: '',
    cronExpression: '',
    dependencies: [],
    description: '',
    enabled: true,
    environmentId: props.environments[0]?.id ?? '',
    handlerParams: {},
    handlerType: 'http',
    intervalSeconds: 60,
    maxConcurrency: 1,
    misfirePolicy: 'ignore',
    name: '',
    retryCount: 0,
    retryIntervalSeconds: 60,
    routeStrategy: 'round_robin',
    secretParams: [],
    shardCount: 1,
    timeoutSeconds: 300,
    triggerType: 'cron',
    // 默认按界面时区（偏好设置里的时区）排期，不写死成上海。
    timezone: getCurrentTimezone(),
  };
}

const formState = ref<JobCenterApi.JobSaveParams>(defaultForm());

const jobOptions = computed(() =>
  props.jobs
    .filter((item) => item.id !== props.job?.id)
    .map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);

const dependencyConditionOptions = computed(() =>
  (['success', 'failure', 'completed'] as JobCenterApi.JobDependency['condition'][]).map(
    (value) => ({
      label: $t(`task-center.options.dependency.${value}`),
      value,
    }),
  ),
);

function dependencyJobOptions(index: number) {
  const selected = new Set(
    dependencies.value
      .filter((_, dependencyIndex) => dependencyIndex !== index)
      .map((dependency) => dependency.jobId),
  );
  return jobOptions.value.map((option) => ({
    ...option,
    disabled: selected.has(option.value),
  }));
}

const utf8Encoder = new TextEncoder();

function agentSelectorWithinLimits(selector: Record<string, string>) {
  const entries = Object.entries(selector);
  return (
    entries.length <= MAX_JOB_AGENT_SELECTOR_PAIRS &&
    entries.every(
      ([key, value]) =>
        key.trim() !== '' &&
        utf8Encoder.encode(key).length <= MAX_AGENT_LABEL_KEY_BYTES &&
        utf8Encoder.encode(value).length <= MAX_AGENT_LABEL_VALUE_BYTES,
    )
  );
}

function addDependency() {
  dependencies.value.push({ condition: 'success', jobId: '' });
}

function removeDependency(index: number) {
  dependencies.value.splice(index, 1);
}

const scheduleOptions = computed(() =>
  (['cron', 'fixed_interval', 'fixed_delay', 'none'] as ScheduleType[]).map((value) => ({
    label: $t(`task-center.options.schedule.${value}`),
    value,
  })),
);

const scriptHandlerSelected = computed(() => isScriptHandler(formState.value.handlerType));
const scriptPermissionMissing = computed(
  () => scriptHandlerSelected.value && !canManageScripts.value,
);
const handlerOptions = computed(() => {
  const handlers: HandlerType[] = canManageScripts.value
    ? ['http', ...SCRIPT_HANDLER_TYPES]
    : ['http'];
  if (scriptHandlerSelected.value && !handlers.includes(formState.value.handlerType)) {
    handlers.push(formState.value.handlerType);
  }
  return handlers.map((value) => ({
    disabled: !canManageScripts.value && isScriptHandler(value),
    label: $t(`task-center.options.handler.${value}`),
    value,
  }));
});
const environmentOptions = computed(() =>
  props.environments.map((item) => ({ label: `${item.name} (${item.code})`, value: item.id })),
);

async function loadDetail() {
  activeTab.value = 'basic';
  errorMessage.value = '';
  dependencies.value = [];
  agentSelectorText.value = '{}';
  formState.value = defaultForm();
  savedHandler.value = { params: {}, secrets: [], type: formState.value.handlerType };
  if (!props.job) return;
  loading.value = true;
  try {
    const detail = await getJobDetailApi(props.job.id);
    const {
      createdAt: _createdAt,
      secretParams,
      status,
      updatedAt: _updatedAt,
      ...editable
    } = detail;
    formState.value = {
      ...editable,
      enabled: status === 'enabled',
      secretParams: [],
    };
    savedHandler.value = {
      params: detail.handlerParams || {},
      secrets: secretParams || [],
      type: detail.handlerType,
    };
    dependencies.value = detail.dependencies.map((item) => ({ ...item }));
    agentSelectorText.value = JSON.stringify(detail.agentSelector || {}, null, 2);
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

watch(open, (value) => {
  if (value) loadDetail();
});

function readAgentSelector() {
  let agentSelector: Record<string, string>;
  try {
    const parsed = JSON.parse(agentSelectorText.value || '{}');
    if (
      !parsed ||
      Array.isArray(parsed) ||
      typeof parsed !== 'object' ||
      Object.values(parsed).some((value) => typeof value !== 'string')
    ) {
      throw new Error('agent selector must map labels to strings');
    }
    agentSelector = parsed;
  } catch {
    message.warning($t('task-center.validation.agentSelector'));
    activeTab.value = 'execution';
    return;
  }
  if (!agentSelectorWithinLimits(agentSelector)) {
    message.warning(
      $t('task-center.validation.agentSelectorLimit', {
        keyBytes: MAX_AGENT_LABEL_KEY_BYTES,
        pairs: MAX_JOB_AGENT_SELECTOR_PAIRS,
        valueBytes: MAX_AGENT_LABEL_VALUE_BYTES,
      }),
    );
    activeTab.value = 'execution';
    return;
  }
  return agentSelector;
}

// 固定间隔以实际保存或启用时刻为起点，预览只显示相对时间。
const intervalOffsets = computed(() => {
  const { triggerType, intervalSeconds } = formState.value;
  if (
    triggerType !== 'fixed_interval' ||
    !intervalSeconds ||
    !Number.isSafeInteger(intervalSeconds) ||
    intervalSeconds < MIN_SCHEDULE_INTERVAL_SECONDS
  )
    return [];
  return Array.from({ length: 5 }, (_, index) => intervalSeconds * (index + 1));
});
const previewTimes = ref<string[]>([]);
const previewing = ref(false);
const matching = ref(false);
const matched = ref<number>();
let previewSeq = 0;
let matchSeq = 0;
watch(
  () => [
    open.value,
    formState.value.triggerType,
    formState.value.cronExpression,
    formState.value.timezone,
  ],
  () => {
    previewSeq++;
    previewTimes.value = [];
    previewing.value = false;
  },
  { flush: 'sync' },
);

async function previewCron(expression = formState.value.cronExpression) {
  if (!expression?.trim()) {
    message.warning($t('task-center.validation.cron'));
    return;
  }
  const seq = ++previewSeq;
  previewing.value = true;
  previewTimes.value = [];
  try {
    const data = await previewJobCronApi(expression.trim(), formState.value.timezone);
    if (seq === previewSeq) previewTimes.value = data.times;
  } catch {
    // HTTP 客户端已经显示调度器的校验错误。
  } finally {
    if (seq === previewSeq) previewing.value = false;
  }
}

// 匹配只需要参数名。不把明文、加密值、HTTP 地址或请求头发往预览接口。
const scriptMatch = computed(() => {
  if (!scriptHandlerSelected.value) return {};
  const handler = handlerConfigRef.value?.collect();
  if (!handler || 'error' in handler)
    return { error: handler?.error ?? $t('task-center.validation.script') };
  return {
    script: String(handler.handlerParams.script),
    paramNames: [
      ...Object.keys(handler.handlerParams.params ?? {}),
      ...handler.secretParams.map((p) => p.name),
    ],
  };
});
watch(
  [
    open,
    () => formState.value.environmentId,
    () => formState.value.handlerType,
    agentSelectorText,
    scriptMatch,
  ],
  () => {
    matchSeq++;
    matched.value = undefined;
    matching.value = false;
  },
);

async function matchAgents() {
  const agentSelector = readAgentSelector();
  if (!agentSelector) return;
  if (!formState.value.environmentId) {
    message.warning($t('task-center.validation.environment'));
    return;
  }
  const script = scriptMatch.value;
  if ('error' in script) {
    message.warning(script.error);
    return;
  }
  const seq = ++matchSeq;
  matched.value = undefined;
  matching.value = true;
  try {
    const data = await matchJobAgentsApi({
      environmentId: formState.value.environmentId,
      handlerType: formState.value.handlerType,
      agentSelector,
      ...script,
    });
    if (seq === matchSeq) matched.value = data.matched;
  } catch {
    // HTTP 客户端已显示错误，不能把请求失败当成零匹配。
  } finally {
    if (seq === matchSeq) matching.value = false;
  }
}

async function submit() {
  if (
    !(await validateEditorForm(formRef.value, () => {
      activeTab.value = 'basic';
    }))
  )
    return;
  try {
    if (formState.value.triggerType === 'cron' && !formState.value.cronExpression?.trim()) {
      message.warning($t('task-center.validation.cron'));
      activeTab.value = 'schedule';
      return;
    }
    if (
      ['fixed_delay', 'fixed_interval'].includes(formState.value.triggerType) &&
      (!formState.value.intervalSeconds ||
        formState.value.intervalSeconds < MIN_SCHEDULE_INTERVAL_SECONDS)
    ) {
      message.warning($t('task-center.validation.interval'));
      activeTab.value = 'schedule';
      return;
    }
    if (scriptPermissionMissing.value) {
      message.warning($t('task-center.validation.scriptPermission'));
      activeTab.value = 'execution';
      return;
    }
    const handler = handlerConfigRef.value?.collect();
    if (!handler || 'error' in handler) {
      message.warning(handler?.error ?? $t('task-center.validation.script'));
      activeTab.value = 'execution';
      return;
    }
    const agentSelector = readAgentSelector();
    if (!agentSelector) return;
    if (dependencies.value.length > MAX_JOB_DEPENDENCIES) {
      message.warning(
        $t('task-center.validation.dependenciesLimit', { max: MAX_JOB_DEPENDENCIES }),
      );
      activeTab.value = 'alert';
      return;
    }
    if (
      dependencies.value.some((dependency) => !dependency.jobId) ||
      new Set(dependencies.value.map((dependency) => dependency.jobId)).size !==
        dependencies.value.length
    ) {
      message.warning($t('task-center.validation.dependencies'));
      activeTab.value = 'alert';
      return;
    }

    saving.value = true;
    const { id: recordId, ...writeFields } = {
      ...formState.value,
      agentSelector,
      dependencies: dependencies.value.map((dependency) => ({ ...dependency })),
      handlerParams: handler.handlerParams,
      id: props.job?.id,
      secretParams: handler.secretParams,
    };
    await (recordId ? updateJobApi({ ...writeFields, id: recordId }) : createJobApi(writeFields));
    message.success($t('task-center.editor.saved'));
    open.value = false;
    emit('success');
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <FormDrawer
    v-model:open="open"
    :title="job ? $t('task-center.jobs.edit') : $t('task-center.jobs.add')"
    :confirm-loading="saving"
    @ok="submit"
    icon="lucide:list-checks"
    :ok-disabled="loading || Boolean(errorMessage)"
    :ok-text="$t('task-center.editor.save')"
    width="min(920px, 100vw)"
  >
    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
    <a-spin :spinning="loading">
      <a-form layout="vertical" ref="formRef" scroll-to-first-error :model="formState">
        <a-tabs v-model:active-key="activeTab">
          <a-tab-pane key="basic" :tab="$t('task-center.editor.basic')">
            <FormSection>
              <a-form-item
                :label="$t('task-center.jobs.name')"
                name="name"
                :rules="[{ required: true, message: $t('task-center.validation.name') }]"
              >
                <a-input v-model:value="formState.name" :maxlength="MAX_JOB_NAME_LENGTH" />
              </a-form-item>
              <a-form-item
                :label="$t('task-center.jobs.code')"
                name="code"
                :rules="[{ required: true, message: $t('task-center.validation.code') }]"
              >
                <a-input
                  v-model:value="formState.code"
                  :disabled="Boolean(job)"
                  :maxlength="MAX_JOB_CODE_LENGTH"
                />
              </a-form-item>
              <a-form-item
                :label="$t('task-center.jobs.environment')"
                name="environmentId"
                :rules="[{ required: true, message: $t('task-center.validation.environment') }]"
              >
                <a-select
                  v-model:value="formState.environmentId"
                  :disabled="scriptPermissionMissing"
                  :options="environmentOptions"
                />
              </a-form-item>
              <a-form-item
                class="field-wide"
                :label="$t('task-center.jobs.description')"
                data-field="description"
              >
                <a-textarea
                  v-model:value="formState.description"
                  :maxlength="MAX_JOB_DESCRIPTION_LENGTH"
                  :rows="3"
                  show-count
                />
              </a-form-item>
              <a-form-item :label="$t('task-center.common.status')" data-field="enabled">
                <a-switch
                  v-model:checked="formState.enabled"
                  :checked-children="$t('task-center.jobs.enabled')"
                  :un-checked-children="$t('task-center.jobs.disabled')"
                />
              </a-form-item>
            </FormSection>
          </a-tab-pane>

          <a-tab-pane key="schedule" :tab="$t('task-center.editor.schedule')">
            <FormSection>
              <a-form-item :label="$t('task-center.jobs.scheduleType')" data-field="triggerType">
                <a-select v-model:value="formState.triggerType" :options="scheduleOptions" />
              </a-form-item>
              <a-form-item
                class="field-wide"
                v-if="formState.triggerType === 'cron'"
                :extra="$t('task-center.jobs.cronHelp')"
                :label="$t('task-center.jobs.cronExpression')"
                data-field="cronExpression"
              >
                <CronExpressionInput
                  v-model:value="formState.cronExpression"
                  :maxlength="MAX_JOB_CRON_LENGTH"
                  placeholder="0 */5 * * * *"
                  @apply="previewCron"
                />
                <div class="mt-2 flex flex-wrap items-center gap-2">
                  <a-button :loading="previewing" size="small" @click="previewCron()">{{
                    $t('system.texts.nextRuns')
                  }}</a-button>
                  <a-tag v-if="previewTimes.length && formState.timezone">{{
                    formState.timezone
                  }}</a-tag>
                  <span
                    v-for="time in previewTimes"
                    :key="time"
                    dir="ltr"
                    class="text-muted-foreground text-xs tabular-nums"
                    >{{ time.replace('T', ' ') }}</span
                  >
                </div>
              </a-form-item>
              <a-form-item
                v-if="['fixed_delay', 'fixed_interval'].includes(formState.triggerType)"
                :extra="
                  formState.triggerType === 'fixed_delay'
                    ? $t('task-center.jobs.fixedDelayHint')
                    : $t('task-center.jobs.fixedIntervalHint')
                "
                :label="$t('task-center.jobs.intervalSeconds')"
                data-field="intervalSeconds"
              >
                <a-input-number
                  v-model:value="formState.intervalSeconds"
                  :min="MIN_SCHEDULE_INTERVAL_SECONDS"
                  class="w-full"
                />
                <div v-if="intervalOffsets.length" class="mt-2 flex flex-wrap items-center gap-2">
                  <span>{{ $t('system.texts.nextRuns') }}</span>
                  <span
                    v-for="seconds in intervalOffsets"
                    :key="seconds"
                    dir="ltr"
                    class="text-muted-foreground text-xs tabular-nums"
                    >+{{ seconds }} s</span
                  >
                </div>
              </a-form-item>
              <a-form-item :label="$t('task-center.jobs.timezone')" data-field="timezone">
                <a-input v-model:value="formState.timezone" :maxlength="MAX_JOB_TIMEZONE_LENGTH" />
              </a-form-item>
              <a-form-item :label="$t('task-center.jobs.misfirePolicy')" data-field="misfirePolicy">
                <a-select
                  v-model:value="formState.misfirePolicy"
                  :options="[
                    { label: $t('task-center.options.misfire.ignore'), value: 'ignore' },
                    { label: $t('task-center.options.misfire.fire_once'), value: 'fire_once' },
                    { label: $t('task-center.options.misfire.catch_up'), value: 'catch_up' },
                  ]"
                />
              </a-form-item>
              <a-form-item
                :label="$t('task-center.jobs.apiTrigger')"
                data-field="apiTriggerEnabled"
              >
                <a-switch v-model:checked="formState.apiTriggerEnabled" />
                <p class="mt-2 text-sm text-muted-foreground">
                  {{ $t('api-management.jobTriggerHint') }}
                </p>
              </a-form-item>
            </FormSection>
          </a-tab-pane>

          <!-- 执行配置表单在保存时取值，没打开过这一页也要渲染。 -->
          <a-tab-pane key="execution" force-render :tab="$t('task-center.editor.execution')">
            <FormSection>
              <a-form-item :label="$t('task-center.jobs.handlerType')" data-field="handlerType">
                <a-select v-model:value="formState.handlerType" :options="handlerOptions" />
              </a-form-item>
              <a-alert
                v-if="scriptPermissionMissing"
                class="mb-4"
                :message="$t('task-center.jobs.scriptPermissionWarning')"
                show-icon
                type="error"
              />
              <a-alert
                v-else-if="scriptHandlerSelected"
                class="mb-4"
                :message="$t('task-center.jobs.scriptExecutionWarning')"
                show-icon
                type="warning"
              />
              <HandlerConfig
                v-if="open"
                ref="handlerConfigRef"
                :environment-id="formState.environmentId"
                :handler-type="formState.handlerType"
                :initial-params="handlerInitialParams"
                :saved-secrets="handlerSavedSecrets"
              />
              <a-form-item
                class="field-wide"
                :label="$t('task-center.jobs.agentSelector')"
                data-field="agentSelector"
              >
                <a-textarea v-model:value="agentSelectorText" :rows="3" placeholder="{}" />
                <div class="text-xs text-muted-foreground">
                  {{ $t('task-center.jobs.agentSelectorHint') }}
                </div>
                <a-space class="mt-2" wrap>
                  <a-button
                    size="small"
                    :loading="matching"
                    data-test="match-agents"
                    @click="matchAgents"
                    >{{ $t('task-center.jobs.matchAgents') }}</a-button
                  >
                  <a-tag v-if="matched !== undefined" :color="matched ? 'green' : 'orange'">{{
                    $t('task-center.jobs.matchedAgents', { count: matched })
                  }}</a-tag>
                </a-space>
              </a-form-item>
              <a-form-item :label="$t('task-center.jobs.routeStrategy')" data-field="routeStrategy">
                <a-select
                  v-model:value="formState.routeStrategy"
                  :options="
                    [
                      'inherit',
                      'first',
                      'last',
                      'round_robin',
                      'random',
                      'consistent_hash',
                      'lfu',
                      'lru',
                      'failover',
                      'busyover',
                      'sharding_broadcast',
                    ].map((value) => ({ label: $t(`task-center.options.route.${value}`), value }))
                  "
                />
              </a-form-item>
              <a-form-item :label="$t('task-center.jobs.blockStrategy')" data-field="blockStrategy">
                <a-select
                  v-model:value="formState.blockStrategy"
                  :options="
                    ['inherit', 'serial', 'discard_later', 'cover_early'].map((value) => ({
                      label: $t(`task-center.options.block.${value}`),
                      value,
                    }))
                  "
                />
              </a-form-item>

              <a-form-item
                :extra="$t('task-center.jobs.shardCountHelp')"
                :label="$t('task-center.jobs.shardCount')"
                data-field="shardCount"
              >
                <a-input-number
                  v-model:value="formState.shardCount"
                  :max="MAX_JOB_SHARD_COUNT"
                  :min="1"
                />
              </a-form-item>

              <a-form-item
                :label="$t('task-center.jobs.maxConcurrency')"
                data-field="maxConcurrency"
              >
                <a-input-number v-model:value="formState.maxConcurrency" :min="1" />
              </a-form-item>
            </FormSection>
          </a-tab-pane>

          <a-tab-pane key="alert" :tab="$t('task-center.editor.alert')">
            <FormSection>
              <a-form-item
                :label="$t('task-center.jobs.timeoutSeconds')"
                data-field="timeoutSeconds"
              >
                <a-input-number v-model:value="formState.timeoutSeconds" :min="1" />
              </a-form-item>

              <a-form-item :label="$t('task-center.jobs.retryCount')" data-field="retryCount">
                <a-input-number v-model:value="formState.retryCount" :min="0" />
              </a-form-item>

              <a-form-item
                :label="$t('task-center.jobs.retryInterval')"
                data-field="retryIntervalSeconds"
              >
                <a-input-number
                  v-model:value="formState.retryIntervalSeconds"
                  :min="1"
                  class="w-full"
                />
              </a-form-item>
              <a-form-item class="field-wide" :label="$t('task-center.jobs.dependencies')">
                <div class="w-full space-y-2">
                  <a-space
                    v-for="(dependency, index) in dependencies"
                    :key="`${index}-${dependency.jobId}`"
                    wrap
                  >
                    <a-select
                      v-model:value="dependency.jobId"
                      option-filter-prop="label"
                      :options="dependencyJobOptions(index)"
                      :placeholder="$t('task-center.jobs.dependencyJob')"
                      allow-clear
                      show-search
                      style="width: min(300px, calc(100vw - 48px))"
                    />
                    <a-select
                      v-model:value="dependency.condition"
                      :options="dependencyConditionOptions"
                      :placeholder="$t('task-center.jobs.dependencyCondition')"
                      style="width: 180px"
                    />
                    <a-button danger type="link" @click="removeDependency(index)">
                      {{ $t('task-center.jobs.removeDependency') }}
                    </a-button>
                  </a-space>
                  <a-button
                    :disabled="
                      dependencies.length >= jobOptions.length ||
                      dependencies.length >= MAX_JOB_DEPENDENCIES
                    "
                    type="dashed"
                    @click="addDependency"
                  >
                    {{ $t('task-center.jobs.addDependency') }}
                  </a-button>
                </div>
              </a-form-item>
            </FormSection>
          </a-tab-pane>
        </a-tabs>
      </a-form>
    </a-spin>
  </FormDrawer>
</template>
