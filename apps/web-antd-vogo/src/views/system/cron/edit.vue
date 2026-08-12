<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { type CronApi, editCronApi } from '#/api/system/cron';
import { $t } from '#/locales';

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
  concurrent: 0,
  status: 1,
  sort: 0,
  remark: '',
});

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
    await nextTick();
    if (props.record) {
      formState.value = {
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
      };
    } else {
      formState.value = {
        name: '',
        groupName: '',
        invokeTarget: '',
        cronExpression: '',
        misfirePolicy: 1,
        concurrent: 0,
        status: 1,
        sort: 0,
        remark: '',
      };
    }
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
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
  <a-modal
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('system.texts.editScheduledTask') : $t('system.texts.addScheduledTask')"
    width="600px"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item :label="$t('system.texts.taskName')" name="name">
        <a-input v-model:value="formState.name" :placeholder="$t('system.texts.enterATaskName')" />
      </a-form-item>
      <a-form-item :label="$t('system.texts.taskGroup')" name="groupName">
        <a-input
          v-model:value="formState.groupName"
          :placeholder="$t('system.texts.enterATaskGroup')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.invocationTarget')" name="invokeTarget">
        <a-input
          v-model:value="formState.invokeTarget"
          :placeholder="$t('system.texts.enterAnInvocationTarget')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.cronExpression')" name="cronExpression">
        <a-input
          v-model:value="formState.cronExpression"
          :placeholder="$t('system.texts.enterACronExpression')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.executionPolicy')" name="misfirePolicy">
        <a-select
          v-model:value="formState.misfirePolicy"
          :placeholder="$t('system.texts.selectAnExecutionPolicy')"
        >
          <a-select-option :value="1">{{ $t('system.texts.runNow') }}</a-select-option>
          <a-select-option :value="2">{{ $t('system.texts.runOnce') }}</a-select-option>
          <a-select-option :value="3">{{ $t('system.texts.cancelExecution') }}</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('system.texts.allowConcurrentExecution')" name="concurrent">
        <a-select v-model:value="formState.concurrent" :placeholder="$t('system.texts.select')">
          <a-select-option :value="0">{{ $t('system.texts.disallowed') }}</a-select-option>
          <a-select-option :value="1">{{ $t('system.texts.allowed') }}</a-select-option>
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
        <a-select v-model:value="formState.status" :placeholder="$t('system.texts.selectAStatus')">
          <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
          <a-select-option :value="0">{{ $t('system.texts.disabled') }}</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('system.texts.remarks')" name="remark">
        <a-textarea
          v-model:value="formState.remark"
          :rows="3"
          :placeholder="$t('system.texts.enterRemarks')"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
