<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type AlertChannel,
  deleteAlertRuleApi,
  getAlertRulesApi,
  type JobCenterApi,
  saveAlertRuleApi,
  setAlertRuleStatusApi,
} from '#/api/job-center';
import { $t } from '#/locales';

import { statusColor, statusText } from '../shared';
import { isValidAlertReceiver } from './receiver-validation';

defineOptions({ name: 'TaskAlertRulesPanel' });

const props = defineProps<{ jobs: JobCenterApi.JobOption[] }>();

const loading = ref(false);
const saving = ref(false);
const errorMessage = ref('');
const rules = ref<JobCenterApi.AlertRule[]>([]);
const editorOpen = ref(false);
const current = ref<JobCenterApi.AlertRule>();
const formRef = ref();
const legacyMultipleChannels = ref(false);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });

function defaultForm(): JobCenterApi.AlertRuleSaveParams {
  return {
    channels: ['email'],
    cooldownSeconds: 300,
    enabled: true,
    eventTypes: ['failed', 'timed_out'],
    jobId: undefined,
    name: '',
    receivers: [],
  };
}

const formState = ref<JobCenterApi.AlertRuleSaveParams>(defaultForm());
const selectedChannel = computed<AlertChannel>({
  get: () => formState.value.channels[0],
  set: (channel) => {
    if (channel === formState.value.channels[0]) return;
    formState.value.channels = [channel];
    formState.value.receivers = [];
    formRef.value?.clearValidate('receivers');
  },
});
const receiverLabel = computed(() =>
  $t(
    selectedChannel.value === 'email'
      ? 'task-center.alertRules.emailReceivers'
      : 'task-center.alertRules.webhookReceivers',
  ),
);
const receiverPlaceholder = computed(() =>
  $t(
    selectedChannel.value === 'email'
      ? 'task-center.alertRules.emailReceiverPlaceholder'
      : 'task-center.alertRules.webhookReceiverPlaceholder',
  ),
);
const receiverRules = computed(() => [
  {
    validator: (_rule: unknown, receivers: unknown) => {
      const values = Array.isArray(receivers) ? receivers : [];
      if (values.length === 0) {
        return Promise.reject(new Error($t('task-center.validation.alertReceivers')));
      }
      if (
        !values.every(
          (receiver) =>
            typeof receiver === 'string' && isValidAlertReceiver(selectedChannel.value, receiver),
        )
      ) {
        const messageKey =
          selectedChannel.value === 'email'
            ? 'task-center.validation.alertEmailReceivers'
            : 'task-center.validation.alertWebhookReceivers';
        return Promise.reject(new Error($t(messageKey)));
      }
      return Promise.resolve();
    },
  },
]);

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  try {
    const result = await getAlertRulesApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    rules.value = result.items;
    pagination.total = result.total;
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

onMounted(loadData);

function edit(record?: JobCenterApi.AlertRule) {
  current.value = record;
  legacyMultipleChannels.value = Boolean(record && record.channels.length > 1);
  const channel =
    record?.channels.find((item) => item === 'email' || item === 'webhook') ?? 'email';
  formState.value = record
    ? {
        channels: [channel],
        cooldownSeconds: record.cooldownSeconds,
        enabled: record.status === 'enabled',
        eventTypes: [...record.eventTypes],
        id: record.id,
        jobId: record.jobId || undefined,
        name: record.name,
        receivers: [...record.receivers],
      }
    : defaultForm();
  editorOpen.value = true;
}

async function submit() {
  try {
    formState.value.receivers = formState.value.receivers
      .map((receiver) => receiver.trim())
      .filter(Boolean);
    await formRef.value?.validateFields();
    saving.value = true;
    await saveAlertRuleApi(formState.value);
    message.success($t('task-center.alertRules.saved'));
    editorOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

async function changeStatus(record: JobCenterApi.AlertRule, enabled: boolean) {
  await setAlertRuleStatusApi(record.id, enabled);
  message.success($t('task-center.alertRules.statusChanged'));
  await loadData();
}

function remove(record: JobCenterApi.AlertRule) {
  Modal.confirm({
    content: $t('task-center.alertRules.deleteConfirm', { name: record.name }),
    title: $t('task-center.alertRules.delete'),
    async onOk() {
      await deleteAlertRuleApi(record.id);
      message.success($t('task-center.alertRules.deleted'));
      await loadData();
    },
  });
}
</script>

<template>
  <div>
    <div class="mb-4 flex items-center justify-between gap-3">
      <span class="text-sm text-muted-foreground">
        {{ $t('task-center.alertRules.description') }}
      </span>
      <a-space>
        <a-button :loading="loading" @click="loadData">
          {{ $t('task-center.common.refresh') }}
        </a-button>
        <a-button v-access:code="'job-center:alert:manage'" type="primary" @click="edit()">
          {{ $t('task-center.alertRules.add') }}
        </a-button>
      </a-space>
    </div>
    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
    <a-table
      :columns="[
        { dataIndex: 'name', title: $t('task-center.alertRules.name') },
        { dataIndex: 'jobId', title: $t('task-center.executions.job'), width: 180 },
        { dataIndex: 'channels', title: $t('task-center.alertRules.channels'), width: 140 },
        { dataIndex: 'status', title: $t('task-center.common.status'), width: 100 },
        { key: 'action', title: $t('task-center.common.actions'), width: 210 },
      ]"
      :data-source="rules"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        showSizeChanger: true,
        showTotal: (total: number) => $t('task-center.common.total', { total }),
        total: pagination.total,
      }"
      row-key="id"
      size="small"
      @change="tableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'jobId'">
          {{
            record.jobName ||
            props.jobs.find((item) => item.id === record.jobId)?.name ||
            $t('task-center.common.all')
          }}
        </template>
        <template v-else-if="column.dataIndex === 'channels'">
          <a-tag v-for="channel in record.channels" :key="channel">{{ channel }}</a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <a-tag :color="statusColor(record.status)">{{ statusText(record.status) }}</a-tag>
        </template>
        <template v-else-if="column.key === 'action'">
          <a-space>
            <a-switch
              v-access:code="'job-center:alert:manage'"
              :checked="record.status === 'enabled'"
              size="small"
              @change="(checked: boolean) => changeStatus(record, checked)"
            />
            <a-button
              v-access:code="'job-center:alert:manage'"
              size="small"
              type="link"
              @click="edit(record)"
            >
              {{ $t('task-center.jobs.edit') }}
            </a-button>
            <a-button
              v-access:code="'job-center:alert:manage'"
              danger
              size="small"
              type="link"
              @click="remove(record)"
            >
              {{ $t('task-center.jobs.delete') }}
            </a-button>
          </a-space>
        </template>
      </template>
      <template #emptyText>
        <a-empty :description="$t('task-center.common.empty')" />
      </template>
    </a-table>

    <a-modal
      v-model:open="editorOpen"
      :confirm-loading="saving"
      :title="current ? $t('task-center.alertRules.edit') : $t('task-center.alertRules.add')"
      width="620px"
      @ok="submit"
    >
      <a-alert
        v-if="legacyMultipleChannels"
        class="mb-4"
        :message="$t('task-center.alertRules.legacyMultipleChannels')"
        show-icon
        type="warning"
      />
      <a-form ref="formRef" :label-col="{ span: 6 }" :model="formState">
        <a-form-item
          :label="$t('task-center.alertRules.name')"
          name="name"
          :rules="[{ required: true, message: $t('task-center.validation.alertRuleName') }]"
        >
          <a-input v-model:value="formState.name" />
        </a-form-item>
        <a-form-item :label="$t('task-center.executions.job')">
          <a-select
            v-model:value="formState.jobId"
            :options="props.jobs.map((item) => ({ label: item.name, value: item.id }))"
            allow-clear
          />
        </a-form-item>
        <a-form-item
          :label="$t('task-center.alertRules.events')"
          name="eventTypes"
          :rules="[{ required: true, message: $t('task-center.validation.alertEvents') }]"
        >
          <a-select
            v-model:value="formState.eventTypes"
            :options="[
              { label: $t('task-center.status.failed'), value: 'failed' },
              { label: $t('task-center.status.timed_out'), value: 'timed_out' },
            ]"
            mode="multiple"
          />
        </a-form-item>
        <a-form-item
          :label="$t('task-center.alertRules.channels')"
          name="channels"
          :rules="[{ required: true, message: $t('task-center.validation.alertChannels') }]"
        >
          <a-select
            v-model:value="selectedChannel"
            :options="[
              { label: 'Email', value: 'email' },
              { label: 'Webhook', value: 'webhook' },
            ]"
          />
        </a-form-item>
        <a-form-item :label="receiverLabel" name="receivers" :rules="receiverRules">
          <a-select
            v-if="selectedChannel === 'email'"
            v-model:value="formState.receivers"
            mode="tags"
            :placeholder="receiverPlaceholder"
          />
          <a-select
            v-else
            v-model:value="formState.receivers"
            mode="tags"
            :placeholder="receiverPlaceholder"
          />
        </a-form-item>
        <a-form-item :label="$t('task-center.alertRules.cooldown')">
          <a-input-number v-model:value="formState.cooldownSeconds" :min="0" class="w-full" />
        </a-form-item>
        <a-form-item :label="$t('task-center.common.status')">
          <a-switch v-model:checked="formState.enabled" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
