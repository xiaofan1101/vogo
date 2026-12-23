<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { MonitorOperationsApi } from '#/api/monitor/operations';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  createAlertRuleApi,
  deleteAlertRuleApi,
  getAlertRuleListApi,
  setAlertRuleStatusApi,
  silenceAlertRuleApi,
  testAlertChannelApi,
  updateAlertRuleApi,
} from '#/api/monitor/operations';
import AlertBotManager from '#/components/alert-bot/alert-bot-manager.vue';
import AlertBotSelect from '#/components/alert-bot/alert-bot-select.vue';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableCellTags from '#/components/table-cell-tags.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { alertChannelLabel, alertChannelOptions, alertMetricLabel } from '#/utils/code-labels';
import { createDatePickerPresets } from '#/utils/date-picker-presets';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { joinList } from '#/utils/list-text';

import { ALERT_METRICS, comparatorsOf, DURATION_METRICS, usesWindow } from './metrics';

defineOptions({ name: 'MonitorAlertRule' });

const { hasAccessByCodes } = useAccess();

const datePickerPresets = computed(() => createDatePickerPresets());
const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const testOpen = ref(false);
const botManagerOpen = ref(false);
const rows = ref<MonitorOperationsApi.AlertRuleItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const search = reactive({
  metric: undefined as string | undefined,
  name: '',
  status: undefined as number | undefined,
});
const form = reactive({
  botIds: [] as string[],
  botUserIds: [] as string[],
  channels: [] as string[],
  comparator: '>' as string,
  consecutiveHits: 1,
  cooldownSeconds: 300,
  id: undefined as string | undefined,
  metric: 'request.error_rate',
  name: '',
  receiverText: '',
  remark: '',
  silencedUntil: '',
  status: 1,
  threshold: 5,
  windowMinutes: 5,
});
/** 时长类规则默认的冷却时间，和后端建表的默认值一致。 */
const DURATION_COOLDOWN_SECONDS = 1800;
const testForm = reactive({ channel: 'email', receiver: '' });

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    title: $t('operations.alert.name'),
    width: LIST_WIDTH.name,
  },
  { dataIndex: 'metric', title: $t('operations.alert.metric'), width: 200 },
  { key: 'condition', title: $t('operations.alert.condition'), width: 180 },
  { dataIndex: 'channels', title: $t('operations.alert.channels'), width: 180 },
  { dataIndex: 'receivers', title: $t('operations.alert.receivers'), width: 260 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'silencedUntil',
    title: $t('operations.alert.silencedUntil'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  createActionColumn(3, 190),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchAction,
  allSelected,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<MonitorOperationsApi.AlertRuleItem>({
  deleteRequest: deleteAlertRuleApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setAlertRuleStatusApi(ids, enabled ? 1 : 2),
});
function silenceUntil(hours: number) {
  return hours > 0 ? new Date(Date.now() + hours * 3_600_000).toISOString() : '';
}
const batchActions = computed(() =>
  hasAccessByCodes(['monitor:alert:silence'])
    ? [
        { key: 'oneHour', hours: 1, label: $t('operations.alert.oneHour') },
        { key: 'oneDay', hours: 24, label: $t('operations.alert.oneDay') },
        { key: 'clearSilence', hours: 0, label: $t('operations.alert.clearSilence') },
      ].map(({ key, hours, label }) => ({
        key,
        label,
        disabled: hours === 0 && !allSelected((row) => Boolean(row.silencedUntil)),
        run: () => handleBatchAction((ids) => silenceAlertRuleApi(ids, silenceUntil(hours))),
      }))
    : [],
);

function resetForm() {
  Object.assign(form, {
    botIds: [],
    botUserIds: [],
    channels: [],
    comparator: '>',
    consecutiveHits: 1,
    cooldownSeconds: 300,
    id: undefined,
    metric: 'request.error_rate',
    name: '',
    receiverText: '',
    remark: '',
    silencedUntil: '',
    status: 1,
    threshold: 5,
    windowMinutes: 5,
  });
}

async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const data = await getAlertRuleListApi({
      metric: applied.value.metric,
      name: applied.value.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.status,
    });
    if (!isCurrent()) return;
    rows.value = data.items;
    pagination.total = data.total;
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

// 换成时长类指标时，原来的比较方式和阈值多半不适用，带出默认值。
function applyMetricDefaults() {
  const duration = DURATION_METRICS[form.metric];
  if (!duration) return;
  form.comparator = '>=';
  form.threshold = duration.threshold;
  form.cooldownSeconds = DURATION_COOLDOWN_SECONDS;
}

function addRule() {
  resetForm();
  editOpen.value = true;
}

function editRule(record: MonitorOperationsApi.AlertRuleItem) {
  resetForm();
  Object.assign(form, {
    botIds: [...(record.botIds || [])],
    botUserIds: [...(record.botUserIds || [])],
    channels: [...(record.channels || [])],
    comparator: record.comparator,
    consecutiveHits: record.consecutiveHits,
    cooldownSeconds: record.cooldownSeconds,
    id: record.id,
    metric: record.metric,
    name: record.name || '',
    remark: record.remark,
    silencedUntil: record.silencedUntil,
    status: record.status,
    threshold: record.threshold,
    windowMinutes: record.windowMinutes,
  });
  editOpen.value = true;
}

const metricHint = computed(() => {
  const duration = DURATION_METRICS[form.metric];
  return duration
    ? $t(`operations.alert.${duration.hint}`, {
        drain: $t('agent-manager.nodes.drain'),
        menu: `${$t('navigation.AgentManager')} → ${$t('navigation.AgentNodes')}`,
      })
    : '';
});

// 机器人渠道的接收方另外选；只选了机器人时不用填接收人。
const needsReceivers = computed(() => form.channels.some((channel) => channel !== 'bot'));

async function saveRule() {
  const receivers = form.receiverText
    .split(/[\n,]/)
    .map((value) => value.trim())
    .filter(Boolean);
  // 编辑时列表里只有打码后的接收人：留空就沿用原来的接收人，不用重填。
  const keepReceivers = Boolean(form.id) && receivers.length === 0;
  if (
    (fieldAccess.canEdit('name') && !form.name.trim()) ||
    (fieldAccess.canEdit('channels') && form.channels.length === 0) ||
    (fieldAccess.canEdit('receivers') &&
      needsReceivers.value &&
      receivers.length === 0 &&
      !keepReceivers) ||
    (form.channels.includes('bot') && form.botIds.length === 0)
  ) {
    message.warning($t('operations.alert.completeRequired'));
    return;
  }
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = { ...form, receivers };
    await (recordId
      ? updateAlertRuleApi({ ...writeFields, id: recordId, keepReceivers })
      : createAlertRuleApi(writeFields));
    message.success($t('operations.common.operationSuccess'));
    editOpen.value = false;
    await refresh();
  } finally {
    saving.value = false;
  }
}

async function changeStatus(record: MonitorOperationsApi.AlertRuleItem, checked: boolean) {
  await setAlertRuleStatusApi([record.id], checked ? 1 : 2);
  await refresh();
}

async function silence(record: MonitorOperationsApi.AlertRuleItem, hours: number) {
  await silenceAlertRuleApi([record.id], silenceUntil(hours));
  message.success($t('operations.common.operationSuccess'));
  await refresh();
}

function removeRule(record: MonitorOperationsApi.AlertRuleItem) {
  Modal.confirm({
    content: $t('operations.alert.deleteConfirm', { name: record.name }),
    title: $t('operations.common.confirm'),
    async onOk() {
      await deleteAlertRuleApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      await loadData();
    },
  });
}

async function testChannel() {
  if (!testForm.receiver.trim()) {
    message.warning($t('operations.alert.receiverRequired'));
    return;
  }
  const result = await testAlertChannelApi(testForm.channel, testForm.receiver.trim());
  message.success($t('operations.alert.testSuccess', { receiver: result.receiverMasked }));
  testOpen.value = false;
}

const {
  applied,
  beginRequest,
  refresh,
  search: handleSearch,
} = useListQuery({
  filters: () => search,
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

function handleReset() {
  search.metric = undefined;
  search.name = '';
  search.status = undefined;
  handleSearch();
}

onMounted(loadData);

const fieldAccess = useFieldAccess('monitor:alert-rule');
</script>

<template>
  <BusinessDataView
    :title="$t('operations.alert.ruleTitle')"
    resource="monitor:alert-rule"
    @restored="loadData"
    @open-deleted="clearBatchSelection"
  >
    <template #search>
      <a-form
        v-access:code="'monitor:alert-rule:list'"
        layout="inline"
        @submit.prevent="handleSearch"
      >
        <a-form-item :label="$t('operations.alert.name')">
          <a-input v-model:value="search.name" allow-clear />
        </a-form-item>
        <a-form-item :label="$t('operations.alert.metric')">
          <a-select
            v-model:value="search.metric"
            allow-clear
            :placeholder="$t('listFilter.all')"
            style="width: 220px"
          >
            <a-select-option v-for="metric in ALERT_METRICS" :key="metric" :value="metric">
              {{ alertMetricLabel(metric) }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('listFilter.status')">
          <DictSelect
            v-model:value="search.status"
            allow-clear
            :placeholder="$t('listFilter.all')"
            style="width: 120px"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <div v-access:code="'monitor:alert-rule:list'" class="flex flex-wrap items-center gap-2">
        <a-button v-access:code="'monitor:alert-rule:manage'" @click="botManagerOpen = true">
          {{ $t('bot.alertBots') }}
        </a-button>
        <a-button v-access:code="'monitor:alert-rule:manage'" @click="testOpen = true">
          {{ $t('operations.alert.testChannel') }}
        </a-button>
        <ListCreateButton v-access:code="'monitor:alert-rule:manage'" @click="addRule">
          {{ $t('operations.common.add') }}
        </ListCreateButton>
      </div></template
    >
    <template #batch>
      <div v-access:code="'monitor:alert-rule:list'" class="flex flex-wrap items-center gap-2">
        <TableBatchActions
          allow-delete
          allow-status
          delete-access-code="monitor:alert-rule:manage"
          :busy="loading"
          :actions="batchActions"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="monitor:alert-rule:manage"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
          @disable="handleBatchStatus(false)"
          @enable="handleBatchStatus(true)"
        /></div
    ></template>
    <div v-access:code="'monitor:alert-rule:list'">
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        :row-selection="batchRowSelection"
        row-key="id"
        @change="
          (page: TablePaginationConfig) => {
            pagination.current = page.current ?? 1;
            pagination.pageSize = page.pageSize ?? pagination.pageSize;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'metric'">
            {{ alertMetricLabel(record.metric) }}
          </template>
          <template v-else-if="column.key === 'condition'">
            {{ record.comparator }} {{ record.threshold }}
          </template>
          <template v-else-if="column.dataIndex === 'channels'">
            <TableCellTags :items="(record.channels ?? []).map(alertChannelLabel)" />
          </template>
          <template v-else-if="column.dataIndex === 'receivers'">
            {{ joinList(record.receivers ?? []) }}
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              :checked="record.status === 1"
              v-access:code="'monitor:alert-rule:manage'"
              :request="(checked: boolean) => changeStatus(record, checked)"
            />
          </template>
          <template v-else-if="column.key === 'action'">
            <TableRowActions>
              <a-button
                v-access:code="'monitor:alert-rule:manage'"
                size="small"
                type="link"
                @click="editRule(record)"
              >
                {{ $t('operations.common.edit') }}
              </a-button>
              <a-dropdown v-access:code="'monitor:alert:silence'">
                <a-button size="small" type="link">{{ $t('operations.alert.silence') }}</a-button>
                <template #overlay>
                  <a-menu>
                    <a-menu-item @click="silence(record, 1)">
                      {{ $t('operations.alert.oneHour') }}
                    </a-menu-item>
                    <a-menu-item @click="silence(record, 24)">
                      {{ $t('operations.alert.oneDay') }}
                    </a-menu-item>
                    <a-menu-item @click="silence(record, 0)">
                      {{ $t('operations.alert.clearSilence') }}
                    </a-menu-item>
                  </a-menu>
                </template>
              </a-dropdown>
              <a-button
                v-access:code="'monitor:alert-rule:manage'"
                danger
                size="small"
                type="link"
                @click="removeRule(record)"
              >
                {{ $t('operations.common.delete') }}
              </a-button>
            </TableRowActions>
          </template>
        </template>
      </a-table>

      <FormDrawer
        v-model:open="editOpen"
        :confirm-loading="saving"
        :title="form.id ? $t('operations.alert.editRule') : $t('operations.alert.addRule')"
        @ok="saveRule"
        icon="lucide:bell-ring"
      >
        <a-alert
          v-if="form.id"
          class="mb-4"
          :message="$t('operations.alert.receiverReentryHint')"
          show-icon
          type="info"
        />
        <a-form layout="vertical" :model="form">
          <FormSection :title="$t('formLayout.basic')" icon="lucide:sliders-horizontal">
            <a-form-item :label="$t('operations.alert.name')" required data-field="name">
              <a-input v-model:value="form.name" />
            </a-form-item>
            <a-form-item :label="$t('operations.alert.metric')" required data-field="metric">
              <a-select v-model:value="form.metric" @change="applyMetricDefaults">
                <a-select-option v-for="metric in ALERT_METRICS" :key="metric" :value="metric">
                  {{ alertMetricLabel(metric) }}
                </a-select-option>
              </a-select>
            </a-form-item>
            <a-form-item :label="$t('operations.alert.condition')" required>
              <a-space wrap>
                <a-select
                  v-if="fieldAccess.canView('comparator')"
                  :disabled="!fieldAccess.canEdit('comparator')"
                  v-model:value="form.comparator"
                  style="width: 90px"
                >
                  <a-select-option
                    v-for="item in comparatorsOf(form.metric)"
                    :key="item"
                    :value="item"
                  >
                    {{ item }}
                  </a-select-option>
                </a-select>
                <a-input-number
                  v-if="fieldAccess.canView('threshold')"
                  :disabled="!fieldAccess.canEdit('threshold')"
                  v-model:value="form.threshold"
                  style="width: 180px"
                />
              </a-space>
              <div v-if="metricHint" class="mt-2 text-sm text-muted-foreground">
                {{ metricHint }}
              </div>
            </a-form-item>
            <a-form-item
              v-if="usesWindow(form.metric)"
              :label="$t('operations.alert.windowMinutes')"
              data-field="windowMinutes"
            >
              <a-input-number v-model:value="form.windowMinutes" :min="1" :max="1440" />
            </a-form-item>
            <a-form-item
              :label="$t('operations.alert.consecutiveHits')"
              data-field="consecutiveHits"
            >
              <a-input-number v-model:value="form.consecutiveHits" :min="1" :max="60" />
            </a-form-item>
            <a-form-item
              :label="$t('operations.alert.cooldownSeconds')"
              data-field="cooldownSeconds"
            >
              <a-input-number v-model:value="form.cooldownSeconds" :min="60" :max="604800" />
            </a-form-item>
          </FormSection>
          <FormSection :title="$t('formLayout.delivery')" icon="lucide:bell">
            <a-form-item
              class="field-wide"
              :label="$t('operations.alert.channels')"
              required
              data-field="channels"
            >
              <a-checkbox-group v-model:value="form.channels" :options="alertChannelOptions()" />
            </a-form-item>
            <a-form-item
              v-if="form.channels.includes('bot')"
              class="field-wide"
              :label="$t('bot.alertBots')"
              required
            >
              <AlertBotSelect v-model:bot-ids="form.botIds" v-model:user-ids="form.botUserIds" />
            </a-form-item>
            <a-form-item
              v-if="needsReceivers || form.channels.length === 0"
              class="field-wide"
              :label="$t('operations.alert.receivers')"
              required
              data-field="receivers"
            >
              <a-textarea
                v-model:value="form.receiverText"
                :placeholder="
                  form.id
                    ? $t('operations.alert.receiverKeepHint')
                    : $t('operations.alert.receiverHint')
                "
                :rows="4"
              />
            </a-form-item>
            <a-form-item :label="$t('operations.alert.silencedUntil')" data-field="silencedUntil">
              <!-- 带时区偏移收发：后端返回 UTC 的 RFC 3339，不带时区的时间会按服务器时区解释。 -->
              <a-date-picker
                v-model:value="form.silencedUntil"
                :presets="datePickerPresets"
                class="w-full"
                show-time
                value-format="YYYY-MM-DDTHH:mm:ssZ"
              />
            </a-form-item>
            <a-form-item :label="$t('operations.common.status')" data-field="status">
              <DictSelect
                v-model:value="form.status"
                type="sys_common_status"
                value-type="number"
              />
            </a-form-item>
            <a-form-item
              class="field-wide"
              :label="$t('operations.common.remark')"
              data-field="remark"
            >
              <a-textarea v-model:value="form.remark" :rows="2" />
            </a-form-item>
          </FormSection>
        </a-form>
      </FormDrawer>

      <AlertBotManager v-model:open="botManagerOpen" />
      <a-modal
        centered
        v-model:open="testOpen"
        :title="$t('operations.alert.testChannel')"
        @ok="testChannel"
      >
        <a-form layout="vertical">
          <a-form-item :label="$t('operations.alert.channel')">
            <a-select
              v-model:value="testForm.channel"
              :options="alertChannelOptions().filter((option) => option.value !== 'bot')"
            />
          </a-form-item>
          <a-form-item :label="$t('operations.alert.receiver')">
            <a-input
              v-model:value="testForm.receiver"
              :placeholder="$t('operations.alert.receiverSingleHint')"
            />
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
