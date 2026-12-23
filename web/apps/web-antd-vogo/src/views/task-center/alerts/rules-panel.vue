<script lang="ts" setup>
import type { AlertChannel, JobCenterApi } from '#/api/job-center';

import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  createAlertRuleApi,
  deleteAlertRuleApi,
  getAlertRulesApi,
  setAlertRuleStatusApi,
  updateAlertRuleApi,
} from '#/api/job-center';
import AlertBotManager from '#/components/alert-bot/alert-bot-manager.vue';
import AlertBotSelect from '#/components/alert-bot/alert-bot-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import ListRefreshButton from '#/components/list-refresh-button.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { alertChannelLabel, alertChannelOptions } from '#/utils/code-labels';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { validateEditorForm } from '#/utils/validate-editor-form';

import { GLOBAL_ALERT_JOB_ID, MAX_ALERT_RECEIVERS, MIN_ALERT_COOLDOWN_SECONDS } from '../shared';
import { isValidAlertReceiver } from './receiver-validation';

defineOptions({ name: 'TaskAlertRulesPanel' });

const props = defineProps<{ jobs: JobCenterApi.JobOption[] }>();

const loading = ref(false);
const saving = ref(false);
const errorMessage = ref('');
const rules = ref<JobCenterApi.AlertRule[]>([]);
const editorOpen = ref(false);
const botManagerOpen = ref(false);
const current = ref<JobCenterApi.AlertRule>();
const formRef = ref();
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });

function defaultForm(): JobCenterApi.AlertRuleSaveParams {
  return {
    botIds: [],
    botUserIds: [],
    channel: 'email',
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
  get: () => formState.value.channel,
  set: (channel) => {
    if (channel === formState.value.channel) return;
    formState.value.channel = channel;
    formState.value.receivers = [];
    formRef.value?.clearValidate('receivers');
  },
});
// 按当前渠道取文案键：站内信、邮件，其余渠道按 Webhook。
function channelKey(inbox: string, email: string, webhook: string) {
  if (selectedChannel.value === 'inbox') return inbox;
  if (selectedChannel.value === 'email') return email;
  return webhook;
}
const receiverLabel = computed(() =>
  $t(
    channelKey(
      'notification-center.inboxReceivers',
      'task-center.alertRules.emailReceivers',
      'task-center.alertRules.webhookReceivers',
    ),
  ),
);
const receiverPlaceholder = computed(() =>
  $t(
    channelKey(
      'notification-center.inboxReceiverPlaceholder',
      'task-center.alertRules.emailReceiverPlaceholder',
      'task-center.alertRules.webhookReceiverPlaceholder',
    ),
  ),
);
const receiverRules = computed(() => [
  {
    validator: (_rule: unknown, receivers: unknown) => {
      const values = Array.isArray(receivers) ? receivers : [];
      if (values.length === 0) {
        return Promise.reject(new Error($t('task-center.validation.alertReceivers')));
      }
      if (values.length > MAX_ALERT_RECEIVERS) {
        return Promise.reject(new Error($t('task-center.validation.alertReceiversLimit')));
      }
      if (
        !values.every(
          (receiver) =>
            typeof receiver === 'string' && isValidAlertReceiver(selectedChannel.value, receiver),
        )
      ) {
        const messageKey = channelKey(
          'notification-center.invalidInboxReceiver',
          'task-center.validation.alertEmailReceivers',
          'task-center.validation.alertWebhookReceivers',
        );
        return Promise.reject(new Error($t(messageKey)));
      }
      return Promise.resolve();
    },
  },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<JobCenterApi.AlertRule>({
  deleteRequest: deleteAlertRuleApi,
  onSuccess: loadData,
  statusRequest: setAlertRuleStatusApi,
});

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

function refresh() {
  clearBatchSelection();
  return loadData();
}

onMounted(loadData);

function edit(record?: JobCenterApi.AlertRule) {
  current.value = record;
  formState.value = record
    ? {
        botIds: [...(record.botIds ?? [])],
        botUserIds: [...(record.botUserIds ?? [])],
        channel: record.channel,
        cooldownSeconds: record.cooldownSeconds,
        enabled: record.status === 'enabled',
        eventTypes: [...record.eventTypes],
        id: record.id,
        // 全局规则的 jobId 为 "0"，编辑时显示为未选择任务。
        jobId: record.jobId === GLOBAL_ALERT_JOB_ID ? undefined : record.jobId,
        name: record.name,
        receivers: [...record.receivers],
      }
    : defaultForm();
  editorOpen.value = true;
}

async function submit() {
  formState.value.receivers = formState.value.receivers
    .map((receiver) => receiver.trim())
    .filter(Boolean);
  if (!(await validateEditorForm(formRef.value))) return;
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = formState.value;
    await (recordId
      ? updateAlertRuleApi({ ...writeFields, id: recordId })
      : createAlertRuleApi(writeFields));
    message.success($t('task-center.alertRules.saved'));
    editorOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

async function changeStatus(record: JobCenterApi.AlertRule, enabled: boolean) {
  await setAlertRuleStatusApi([record.id], enabled);
  message.success($t('task-center.alertRules.statusChanged'));
  await loadData();
}

function remove(record: JobCenterApi.AlertRule) {
  Modal.confirm({
    content: $t('task-center.alertRules.deleteConfirm', { name: record.name }),
    title: $t('task-center.alertRules.delete'),
    async onOk() {
      await deleteAlertRuleApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('task-center.alertRules.deleted'));
      await loadData();
    },
  });
}
useFieldAccess('job-center:alert');
</script>

<template>
  <!-- 「告警规则」标题由外层写：任务告警页写成小标题，任务的抽屉写成抽屉标题。 -->
  <section>
    <a-alert
      class="mb-4"
      :message="$t('task-center.alertRules.description')"
      show-icon
      type="info"
    />
    <ListPageToolbar class="mb-4">
      <template #batch>
        <TableBatchActions
          allow-delete
          allow-status
          delete-access-code="job-center:alert:manage"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="job-center:alert:manage"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
          @disable="handleBatchStatus(false)"
          @enable="handleBatchStatus(true)"
        />
      </template>
      <template #actions>
        <a-button v-access:code="'job-center:alert:manage'" @click="botManagerOpen = true">
          {{ $t('bot.alertBots') }}
        </a-button>
        <ListRefreshButton :loading="loading" @click="refresh" />
        <ListCreateButton v-access:code="'job-center:alert:manage'" @click="edit()">
          {{ $t('task-center.alertRules.add') }}
        </ListCreateButton>
      </template>
    </ListPageToolbar>
    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />

    <a-table
      :scroll="{ x: 'max-content' }"
      :columns="[
        { dataIndex: 'name', ellipsis: true, title: $t('task-center.alertRules.name'), width: 240 },
        { dataIndex: 'jobId', title: $t('task-center.executions.job'), width: LIST_WIDTH.id },
        { dataIndex: 'channel', title: $t('task-center.alertRules.channel'), width: 140 },
        { dataIndex: 'status', title: $t('task-center.common.status'), width: LIST_WIDTH.status },
        ...createAuditColumns(),
        createActionColumn(2),
      ]"
      :data-source="rules"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        showSizeChanger: true,
        total: pagination.total,
      }"
      :row-selection="batchRowSelection"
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
        <template v-else-if="column.dataIndex === 'channel'">
          <a-tag>{{ alertChannelLabel(record.channel) }}</a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'job-center:alert:manage'"
            :checked="record.status === 'enabled'"
            :request="(checked: boolean) => changeStatus(record, checked)"
          />
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'edit',
              label: $t('task-center.jobs.edit'),
              access: 'job-center:alert:manage',
              run: () => edit(record),
            },
            {
              key: 'remove',
              label: $t('task-center.jobs.delete'),
              access: 'job-center:alert:manage',
              danger: true,
              run: () => remove(record),
            },
          ]"
        />
      </template>
      <template #emptyText>
        <a-empty :description="$t('task-center.common.empty')" />
      </template>
    </a-table>

    <FormDrawer
      v-model:open="editorOpen"
      :confirm-loading="saving"
      :title="current ? $t('task-center.alertRules.edit') : $t('task-center.alertRules.add')"
      @ok="submit"
      icon="lucide:bell-ring"
    >
      <a-form layout="vertical" ref="formRef" scroll-to-first-error :model="formState">
        <FormSection>
          <a-form-item
            :label="$t('task-center.alertRules.name')"
            name="name"
            :rules="[{ required: true, message: $t('task-center.validation.alertRuleName') }]"
          >
            <a-input v-model:value="formState.name" />
          </a-form-item>
          <a-form-item :label="$t('task-center.executions.job')" data-field="jobId">
            <a-select
              v-model:value="formState.jobId"
              :options="props.jobs.map((item) => ({ label: item.name, value: item.id }))"
              allow-clear
            />
          </a-form-item>
          <a-form-item
            class="field-wide"
            :label="$t('task-center.alertRules.events')"
            name="eventTypes"
            :rules="[{ required: true, message: $t('task-center.validation.alertEvents') }]"
          >
            <a-select
              v-model:value="formState.eventTypes"
              option-filter-prop="label"
              :options="[
                { label: $t('task-center.status.failed'), value: 'failed' },
                { label: $t('task-center.status.timed_out'), value: 'timed_out' },
              ]"
              mode="multiple"
            />
          </a-form-item>
          <a-form-item
            :label="$t('task-center.alertRules.channel')"
            name="channel"
            :rules="[{ required: true, message: $t('task-center.validation.alertChannel') }]"
          >
            <a-select v-model:value="selectedChannel" :options="alertChannelOptions()" />
          </a-form-item>
          <a-form-item
            v-if="selectedChannel === 'bot'"
            class="field-wide"
            :label="$t('bot.alertBots')"
            name="botIds"
            :rules="[{ required: true, message: $t('bot.selectAlertBots') }]"
          >
            <AlertBotSelect
              v-model:bot-ids="formState.botIds"
              v-model:user-ids="formState.botUserIds"
            />
          </a-form-item>
          <a-form-item
            v-else
            class="field-wide"
            :extra="
              selectedChannel === 'webhook'
                ? $t('task-center.alertRules.webhookReceiversHelp')
                : $t('task-center.alertRules.emailReceiversHelp')
            "
            :label="receiverLabel"
            name="receivers"
            :rules="receiverRules"
          >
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
          <a-form-item
            :extra="$t('task-center.alertRules.cooldownHelp')"
            :label="$t('task-center.alertRules.cooldown')"
            data-field="cooldownSeconds"
          >
            <a-input-number
              v-model:value="formState.cooldownSeconds"
              :min="MIN_ALERT_COOLDOWN_SECONDS"
              class="w-full"
            />
          </a-form-item>
          <a-form-item :label="$t('task-center.common.status')" data-field="enabled">
            <a-switch v-model:checked="formState.enabled" />
          </a-form-item>
        </FormSection>
      </a-form>
    </FormDrawer>
    <AlertBotManager v-model:open="botManagerOpen" />
  </section>
</template>
