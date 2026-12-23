<script lang="ts" setup>
import type { CronApi } from '#/api/system/cron';

import { computed, nextTick, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import {
  createCronApi,
  getCronHandlersApi,
  previewCronApi,
  updateCronApi,
} from '#/api/system/cron';
import CronExpressionInput from '#/components/cron-expression-input.vue';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';
import { labelText } from '#/utils/list-text';
import { validateEditorForm } from '#/utils/validate-editor-form';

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
  remark: '',
});

const PREVIEW_DELAY_MS = 400;

const handlers = ref<string[]>([]);
const handlerOptions = computed(() =>
  handlers.value.map((name) => ({
    label: cronHandlerLabel(name),
    value: name,
  })),
);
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
  clearTimeout(previewTimer);
  loadPreview(formState.value.cronExpression);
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
          remark: '',
        };
    clearTimeout(previewTimer);
    await loadPreview(formState.value.cronExpression);
  }
});

async function handleOk() {
  if (!(await validateEditorForm(formRef.value))) return;
  try {
    confirmLoading.value = true;
    const { id: recordId, ...writeFields } = formState.value;
    await (recordId ? updateCronApi({ ...writeFields, id: recordId }) : createCronApi(writeFields));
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
            option-filter-prop="label"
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
          <CronExpressionInput v-model:value="formState.cronExpression" @apply="applyGenerator" />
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
.cron-preview {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  margin-top: 8px;
  font-size: 12px;
  color: var(--ant-color-text-secondary);
}
</style>
