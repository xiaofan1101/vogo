<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type AlertChannel,
  type AlertDeliveryStatus,
  cancelAlertEventApi,
  getAlertEventsApi,
  getAlertRulesApi,
  type JobCenterApi,
  retryAlertEventApi,
} from '#/api/job-center';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';

import { statusColor, statusText } from '../shared';

defineOptions({ name: 'TaskAlertEventsPanel' });

const props = defineProps<{ jobs: JobCenterApi.JobOption[] }>();

const loading = ref(false);
const errorMessage = ref('');
const events = ref<JobCenterApi.AlertEvent[]>([]);
const rules = ref<JobCenterApi.AlertRule[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({
  channel: undefined as AlertChannel | undefined,
  executionId: '',
  jobId: undefined as string | undefined,
  ruleId: undefined as string | undefined,
  status: undefined as AlertDeliveryStatus | undefined,
});

// The filter and the channel column share these names.
const channelOptions = computed<{ label: string; value: AlertChannel }[]>(() => [
  { label: $t('notification-center.inbox'), value: 'inbox' },
  { label: 'Email', value: 'email' },
  { label: 'Webhook', value: 'webhook' },
]);

function channelLabel(channel: AlertChannel) {
  return channelOptions.value.find((option) => option.value === channel)?.label ?? channel;
}

const columns = computed(() => [
  { dataIndex: 'ruleName', title: $t('task-center.alertEvents.rule'), width: 180 },
  { dataIndex: 'jobName', title: $t('task-center.alertEvents.job'), width: 220 },
  { dataIndex: 'executionId', title: $t('task-center.alertEvents.execution'), width: 190 },
  { dataIndex: 'eventType', title: $t('task-center.alertEvents.eventType'), width: 110 },
  { dataIndex: 'channel', title: $t('task-center.alertEvents.channel'), width: 100 },
  { dataIndex: 'receiver', title: $t('task-center.alertEvents.receiver'), width: 220 },
  { dataIndex: 'retryCount', title: $t('task-center.alertEvents.retryCount'), width: 100 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'scheduledAt',
    title: $t('task-center.alertEvents.scheduledAt'),
    width: 180,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'sentAt',
    title: $t('task-center.alertEvents.sentAt'),
    width: 180,
  },
  { dataIndex: 'errorMessage', title: $t('task-center.alertEvents.error'), width: 220 },
  { dataIndex: 'status', title: $t('task-center.common.status'), width: 100 },
  { fixed: 'right' as const, key: 'action', title: $t('task-center.common.actions'), width: 90 },
]);

async function loadAllRules() {
  const items: JobCenterApi.AlertRule[] = [];
  let page = 1;
  let total = 1;
  while (items.length < total) {
    const result = await getAlertRulesApi({ page, pageSize: 100 });
    items.push(...result.items);
    total = result.total;
    if (result.items.length === 0) break;
    page += 1;
  }
  rules.value = items;
}

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  try {
    const result = await getAlertEventsApi({
      channel: filters.channel,
      executionId: filters.executionId.trim() || undefined,
      jobId: filters.jobId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      ruleId: filters.ruleId,
      status: filters.status,
    });
    events.value = result.items;
    pagination.total = result.total;
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

function search() {
  pagination.current = 1;
  loadData();
}

function reset() {
  filters.channel = undefined;
  filters.executionId = '';
  filters.jobId = undefined;
  filters.ruleId = undefined;
  filters.status = undefined;
  search();
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

function retry(record: JobCenterApi.AlertEvent) {
  Modal.confirm({
    content: $t('task-center.alertEvents.retryConfirm'),
    title: $t('task-center.alertEvents.retry'),
    async onOk() {
      await retryAlertEventApi(record.id);
      message.success($t('task-center.alertEvents.retryQueued'));
      await loadData();
    },
  });
}

function cancel(record: JobCenterApi.AlertEvent) {
  Modal.confirm({
    content: $t('task-center.alertEvents.cancelConfirm'),
    title: $t('task-center.alertEvents.cancel'),
    async onOk() {
      await cancelAlertEventApi(record.id);
      message.success($t('task-center.alertEvents.cancelled'));
      await loadData();
    },
  });
}

onMounted(async () => {
  try {
    await Promise.all([loadAllRules(), loadData()]);
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  }
});
</script>

<template>
  <section>
    <h2 class="mb-3 text-base font-semibold">{{ $t('task-center.alertEvents.title') }}</h2>
    <a-alert
      class="mb-4"
      :message="$t('task-center.alertEvents.description')"
      show-icon
      type="info"
    />
    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
    <ListPageToolbar class="mb-4">
      <template #search>
        <a-form layout="inline" @submit.prevent="search">
          <a-form-item :label="$t('task-center.alertEvents.rule')">
            <a-select
              v-model:value="filters.ruleId"
              :options="rules.map((item) => ({ label: item.name, value: item.id }))"
              allow-clear
              show-search
              style="width: 190px"
            />
          </a-form-item>
          <a-form-item :label="$t('task-center.alertEvents.job')">
            <a-select
              v-model:value="filters.jobId"
              :options="props.jobs.map((item) => ({ label: item.name, value: item.id }))"
              allow-clear
              show-search
              style="width: 190px"
            />
          </a-form-item>
          <a-form-item :label="$t('task-center.alertEvents.execution')">
            <a-input v-model:value="filters.executionId" allow-clear style="width: 190px" />
          </a-form-item>
          <a-form-item :label="$t('task-center.alertEvents.channel')">
            <a-select
              v-model:value="filters.channel"
              :options="channelOptions"
              allow-clear
              style="width: 120px"
            />
          </a-form-item>
          <a-form-item :label="$t('task-center.common.status')">
            <a-select
              v-model:value="filters.status"
              :options="
                ['queued', 'sending', 'sent', 'failed', 'cancelled'].map((value) => ({
                  label: $t(`task-center.status.${value}`),
                  value,
                }))
              "
              allow-clear
              style="width: 130px"
            />
          </a-form-item>
          <a-form-item>
            <a-button type="primary" html-type="submit">{{ $t('common.search') }}</a-button>
            <a-button class="ml-2" @click="reset">{{ $t('common.reset') }}</a-button>
          </a-form-item>
        </a-form>
      </template>
      <template #actions>
        <a-button :loading="loading" @click="loadData">
          {{ $t('common.refresh') }}
        </a-button>
      </template>
    </ListPageToolbar>

    <a-table
      :columns="columns"
      :data-source="events"
      :loading="loading"
      :pagination="pagination"
      :scroll="{ x: 1900 }"
      row-key="id"
      size="small"
      @change="tableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'status'">
          <a-tag :color="statusColor(record.status)">{{ statusText(record.status) }}</a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'jobName'">
          {{ record.jobName }} ({{ record.jobCode }})
        </template>
        <template v-else-if="column.dataIndex === 'channel'">
          {{ channelLabel(record.channel) }}
        </template>
        <template v-else-if="column.dataIndex === 'eventType'">
          {{ $t(`task-center.status.${record.eventType}`) }}
        </template>
        <template v-else-if="column.dataIndex === 'errorMessage'">
          <a-tooltip v-if="record.errorMessage" :title="record.errorMessage">
            <span>{{ record.errorMessage }}</span>
          </a-tooltip>
          <span v-else>-</span>
        </template>
        <template v-else-if="column.key === 'action'">
          <a-button
            v-if="record.status === 'failed'"
            v-access:code="'job-center:alert:manage'"
            size="small"
            type="link"
            @click="retry(record)"
          >
            {{ $t('task-center.alertEvents.retry') }}
          </a-button>
          <a-button
            v-if="record.status === 'queued' || record.status === 'sending'"
            v-access:code="'job-center:alert:manage'"
            danger
            size="small"
            type="link"
            @click="cancel(record)"
          >
            {{ $t('task-center.alertEvents.cancel') }}
          </a-button>
        </template>
      </template>
    </a-table>
  </section>
</template>
