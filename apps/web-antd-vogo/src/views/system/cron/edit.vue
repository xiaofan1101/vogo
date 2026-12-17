<script lang="ts" setup>
import type { CronRule } from './cron-builder';

import type { CronApi } from '#/api/system/cron';

import { computed, nextTick, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { editCronApi, getCronHandlersApi, previewCronApi } from '#/api/system/cron';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';
import { labelText } from '#/utils/list-text';
import { validateEditorForm } from '#/utils/validate-editor-form';

import { buildCronExpression, CRON_RULE_KINDS, DEFAULT_CRON_RULE } from './cron-builder';
import { cronHandlerLabel } from './cron-status';

defineOptions({ name: 'CronEdit' });

const props = defineProps<{
  record?: CronApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<CronApi.EditParams>({
  name: '',
  groupName: '',
  invokeTarget: '',
  cronExpression: '',
  misfirePolicy: 1,
  concurrent: false,
  status: 1,
  sort: 0,
  remark: '',
});

const PREVIEW_DELAY_MS = 400;
const WEEKDAYS = [1, 2, 3, 4, 5, 6, 0];

const handlers = ref<string[]>([]);
const handlerOptions = computed(() =>
  handlers.value.map((name) => ({
    label: cronHandlerLabel(name),
    value: name,
  })),
);
const generatorOpen = ref(false);
const rule = ref<CronRule>({ ...DEFAULT_CRON_RULE });
const previewTimes = ref<string[]>([]);
const previewError = ref(false);
let previewTimer: ReturnType<typeof setTimeout> | undefined;
let previewSequence = 0;

async function loadPreview(expression: string) {
  const current = ++previewSequence;
  if (!expression.trim()) {
    previewTimes.value = [];
    previewError.value = false;
    return;
  }
  try {
    const data = await previewCronApi(expression);
    if (current !== previewSequence) return;
    previewTimes.value = data.times;
    previewError.value = !data.valid;
  } catch {
    if (current !== previewSequence) return;
    previewTimes.value = [];
    previewError.value = true;
  }
}

// 表达式变化后稍等再预览，避免每敲一个字符都请求一次。
watch(
  () => formState.value.cronExpression,
  (expression) => {
    clearTimeout(previewTimer);
    previewTimer = setTimeout(() => loadPreview(expression), PREVIEW_DELAY_MS);
  },
);

function applyGenerator() {
  formState.value.cronExpression = buildCronExpression(rule.value);
  clearTimeout(previewTimer);
  loadPreview(formState.value.cronExpression);
  generatorOpen.value = false;
}

const rules = computed(() => ({
  name: [{ message: $t('system.texts.enterATaskName'), required: true, trigger: 'blur' }],
  invokeTarget: [
    { message: $t('system.texts.enterAnInvocationTarget'), required: true, trigger: 'blur' },
  ],
  cronExpression: [
    { message: $t('system.texts.enterACronExpression'), required: true, trigger: 'blur' },
  ],
}));

watch(open, async (val) => {
  if (val) {
    const result = await getCronHandlersApi();
    handlers.value = result.items;
    await nextTick();
    formState.value = props.record
      ? {
          id: props.record.id,
          name: props.record.name,
          groupName: props.record.groupName,
          invokeTarget: props.record.invokeTarget,
          cronExpression: props.record.cronExpression,
          misfirePolicy: props.record.misfirePolicy,
          concurrent: props.record.concurrent,
          status: props.record.status,
          sort: props.record.sort,
          remark: props.record.remark,
        }
      : {
          name: '',
          groupName: '',
          invokeTarget: '',
          cronExpression: '',
          misfirePolicy: 1,
          concurrent: false,
          status: 1,
          sort: 0,
          remark: '',
        };
    generatorOpen.value = false;
    clearTimeout(previewTimer);
    await loadPreview(formState.value.cronExpression);
  }
});

async function handleOk() {
  if (!(await validateEditorForm(formRef.value))) return;
  try {
    confirmLoading.value = true;
    await editCronApi(formState.value);
    message.success($t('system.texts.operationSuccessful'));
    open.value = false;
    emit('success');
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <FormDrawer
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('system.texts.editScheduledTask') : $t('system.texts.addScheduledTask')"
    @ok="handleOk"
    icon="lucide:clock"
  >
    <a-form layout="vertical" ref="formRef" scroll-to-first-error :model="formState" :rules="rules">
      <FormSection :title="$t('formLayout.basic')" icon="lucide:file-text">
        <a-form-item :label="$t('system.texts.taskName')" name="name">
          <a-input
            v-model:value="formState.name"
            :placeholder="$t('system.texts.enterATaskName')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.taskGroup')" name="groupName">
          <a-input
            v-model:value="formState.groupName"
            :placeholder="$t('system.texts.enterATaskGroup')"
          />
        </a-form-item>
        <a-form-item
          class="field-wide"
          :label="$t('system.texts.invocationTarget')"
          name="invokeTarget"
        >
          <a-select
            v-model:value="formState.invokeTarget"
            :not-found-content="$t('system.texts.noCronHandlers')"
            :options="handlerOptions"
            :placeholder="$t('system.texts.enterAnInvocationTarget')"
            show-search
          />
        </a-form-item>
      </FormSection>
      <FormSection :title="$t('formLayout.settings')" icon="lucide:clock">
        <a-form-item
          class="field-wide"
          :label="$t('system.texts.cronExpression')"
          name="cronExpression"
        >
          <a-input-group compact class="cron-expression-input">
            <a-input
              v-model:value="formState.cronExpression"
              :placeholder="$t('system.texts.enterACronExpression')"
            />
            <a-button data-test="cron-generator-toggle" @click="generatorOpen = !generatorOpen">
              {{ $t('system.texts.cronGenerator') }}
            </a-button>
          </a-input-group>
          <div v-if="generatorOpen" class="cron-generator">
            <a-select
              v-model:value="rule.kind"
              :options="
                CRON_RULE_KINDS.map((kind) => ({
                  label: $t(`system.texts.cronRule.${kind}`),
                  value: kind,
                }))
              "
              class="cron-generator-kind"
            />
            <template v-if="rule.kind === 'everyMinutes'">
              <a-input-number v-model:value="rule.minutes" :max="59" :min="1" />
              <span>{{ $t('system.texts.minutes') }}</span>
            </template>
            <a-select
              v-if="rule.kind === 'weekly'"
              v-model:value="rule.weekday"
              :options="
                WEEKDAYS.map((day) => ({ label: $t(`system.texts.weekdays.${day}`), value: day }))
              "
              class="cron-generator-day"
            />
            <template v-if="rule.kind === 'monthly'">
              <a-input-number v-model:value="rule.day" :max="28" :min="1" />
              <span>{{ $t('system.texts.dayOfMonth') }}</span>
            </template>
            <template
              v-if="rule.kind === 'daily' || rule.kind === 'weekly' || rule.kind === 'monthly'"
            >
              <a-input-number v-model:value="rule.hour" :max="23" :min="0" />
              <span>:</span>
            </template>
            <a-input-number
              v-if="rule.kind !== 'everyMinutes'"
              v-model:value="rule.minute"
              :max="59"
              :min="0"
            />
            <a-button data-test="cron-generator-apply" type="primary" @click="applyGenerator">
              {{ $t('system.texts.apply') }}
            </a-button>
          </div>
          <div class="cron-preview">
            <span v-if="previewError" class="text-destructive">
              {{ $t('system.texts.cronExpressionInvalid') }}
            </span>
            <template v-else-if="previewTimes.length > 0">
              <span>{{ labelText($t('system.texts.nextRuns')) }}</span>
              <span v-for="time in previewTimes" :key="time" class="cron-preview-time">{{
                time
              }}</span>
            </template>
          </div>
        </a-form-item>
        <a-form-item :label="$t('system.texts.cronMisfirePolicy')" name="misfirePolicy">
          <a-select
            v-model:value="formState.misfirePolicy"
            :placeholder="$t('system.texts.selectAnExecutionPolicy')"
          >
            <a-select-option :value="0">{{ $t('system.texts.cronSkipMissed') }}</a-select-option>
            <a-select-option :value="1">{{ $t('system.texts.cronRunMissedOnce') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('system.texts.allowConcurrentExecution')" name="concurrent">
          <a-select v-model:value="formState.concurrent" :placeholder="$t('system.texts.select')">
            <a-select-option :value="false">{{ $t('system.texts.disallowed') }}</a-select-option>
            <a-select-option :value="true">{{ $t('system.texts.allowed') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('system.texts.sortOrder')" name="sort">
          <a-input-number
            v-model:value="formState.sort"
            :min="0"
            :placeholder="$t('system.texts.enterASortOrder')"
            style="width: 100%"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.status')" name="status">
          <DictSelect
            v-model:value="formState.status"
            :placeholder="$t('system.texts.selectAStatus')"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item class="field-wide" :label="$t('system.texts.remarks')" name="remark">
          <a-textarea
            v-model:value="formState.remark"
            :rows="3"
            :placeholder="$t('system.texts.enterRemarks')"
          />
        </a-form-item>
      </FormSection>
    </a-form>
  </FormDrawer>
</template>

<style scoped>
.cron-expression-input {
  display: flex;
}

.cron-generator {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  padding: 12px;
  margin-top: 8px;
  background: var(--ant-color-fill-quaternary);
  border-radius: 6px;
}

.cron-generator-kind {
  width: 140px;
}

.cron-generator-day {
  width: 100px;
}

.cron-preview {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  margin-top: 8px;
  font-size: 12px;
  color: var(--ant-color-text-secondary);
}
</style>
