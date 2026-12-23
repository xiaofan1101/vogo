<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { MonitorOperationsApi } from '#/api/monitor/operations';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import {
  acknowledgeAlertIncidentApi,
  getAlertIncidentDetailApi,
  getAlertIncidentListApi,
  resolveAlertIncidentApi,
} from '#/api/monitor/operations';
import BusinessDataView from '#/components/business-data-view.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { alertChannelLabel, alertMetricLabel } from '#/utils/code-labels';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

import { statusColor, statusText } from '../../task-center/shared';
import { ALERT_METRICS } from '../alert-rule/metrics';
import {
  alertIncidentStatusColor,
  alertIncidentStatusLabel,
  canAcknowledgeAlertIncident,
  canResolveAlertIncident,
} from './status';

defineOptions({ name: 'MonitorAlertIncident' });
const { listExport, setListExport } = useListExport();
const { hasAccessByCodes } = useAccess();
const loading = ref(false);
const detailOpen = ref(false);
const rows = ref<MonitorOperationsApi.AlertIncidentItem[]>([]);
const detail = ref<MonitorOperationsApi.AlertIncidentItem>();
const listTotal = useListTotal();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  showTotal: listTotal.text,
  total: 0,
});
const search = reactive({
  metric: undefined as string | undefined,
  status: undefined as string | undefined,
});
const columns = computed(() => [
  { fixed: 'left' as const, dataIndex: 'ruleName', title: $t('operations.alert.rule'), width: 220 },
  { dataIndex: 'metric', title: $t('operations.alert.metric'), width: 200 },
  {
    align: 'right' as const,
    dataIndex: 'currentValue',
    title: $t('operations.alert.currentValue'),
    width: 130,
  },
  {
    align: 'right' as const,
    dataIndex: 'thresholdValue',
    title: $t('operations.alert.threshold'),
    width: 120,
  },
  {
    dataIndex: 'occurrenceCount',
    align: 'right' as const,
    title: $t('operations.alert.occurrences'),
    width: 130,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'lastSeenAt',
    title: $t('operations.alert.lastSeenAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
  createActionColumn(3, 210),
]);
const deliveryColumns = computed(() => [
  { dataIndex: 'kind', title: $t('operations.alert.deliveryKind'), width: 110 },
  { dataIndex: 'channel', title: $t('operations.alert.channel'), width: 100 },
  { dataIndex: 'receiverMasked', title: $t('operations.alert.receiver'), width: 220 },
  {
    dataIndex: 'retryCount',
    align: 'right' as const,
    title: $t('operations.common.retryCount'),
    width: 100,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'sentAt',
    title: $t('operations.alert.sentAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'error', title: $t('operations.common.error'), width: 280 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
]);

const canBatch = computed(() => hasAccessByCodes(['monitor:alert:acknowledge']));
const {
  clearSelection: clearBatchSelection,
  loadingAction: batchLoading,
  selectedIds: batchIds,
  rowSelection: batchSelection,
  handleBatchAction,
} = useTableBatchSelection<MonitorOperationsApi.AlertIncidentItem>({
  onSuccess: () => loadData(),
  getCheckboxProps: (row) => ({ disabled: row.status !== 'firing' }),
});
async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const listParams = {
      ...applied.value,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getAlertIncidentListApi({
      ...listParams,
      ...listTotal.position(listParams),
    });
    if (!isCurrent()) return;
    setListExport('alert_incident', listParams, data);

    rows.value = data.items;
    listTotal.update(pagination, listParams, data, getAlertIncidentListApi);
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

async function showDetail(record: MonitorOperationsApi.AlertIncidentItem) {
  const result = await getAlertIncidentDetailApi(record.id);
  detail.value = result.item;
  detailOpen.value = true;
}

async function acknowledge(record: MonitorOperationsApi.AlertIncidentItem) {
  await acknowledgeAlertIncidentApi([record.id]);
  await refresh();
  // 只在详情还开着、看的正是这条事件时刷新详情；关掉的详情不重新打开。
  if (detailOpen.value && detail.value?.id === record.id) await showDetail(record);
}

async function resolve(record: MonitorOperationsApi.AlertIncidentItem) {
  await resolveAlertIncidentApi(record.id);
  await refresh();
  if (detailOpen.value && detail.value?.id === record.id) await showDetail(record);
}

const {
  applied,
  beginRequest,
  refresh,
  search: handleSearch,
} = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => search,
  load: loadData,
  pagination,
});

function handleReset() {
  search.metric = undefined;
  search.status = undefined;
  handleSearch();
}

onMounted(loadData);

useFieldAccess('monitor:alert-incident');
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('operations.alert.incidentTitle')"
    resource="monitor:alert-incident"
    @restored="refresh"
    @open-deleted="clearBatchSelection"
  >
    <template v-if="canBatch" #batch
      ><TableBatchActions
        :busy="loading"
        :selected-count="batchIds.length"
        :loading-action="batchLoading"
        @clear="clearBatchSelection"
        :actions="[
          {
            key: 'acknowledge',
            label: $t('operations.alert.acknowledge'),
            run: () => handleBatchAction(acknowledgeAlertIncidentApi),
          },
        ]"
    /></template>
    <template #search>
      <a-form v-access:code="'monitor:alert:list'" layout="inline" @submit.prevent="handleSearch">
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
          <a-select
            v-model:value="search.status"
            allow-clear
            :placeholder="$t('listFilter.all')"
            style="width: 150px"
          >
            <a-select-option value="firing">{{ $t('operations.alert.firing') }}</a-select-option>
            <a-select-option value="acknowledged">
              {{ $t('operations.alert.acknowledged') }}
            </a-select-option>
            <a-select-option value="resolved">
              {{ $t('operations.alert.resolved') }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <div v-access:code="'monitor:alert:list'">
      <a-table
        :row-selection="canBatch ? batchSelection : undefined"
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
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
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag :color="alertIncidentStatusColor(record.status)">
              {{ alertIncidentStatusLabel(record.status) }}
            </a-tag>
          </template>
          <TableRowActions
            v-else-if="column.key === 'action'"
            :items="[
              {
                key: 'showDetail',
                label: $t('operations.common.detail'),
                run: () => showDetail(record),
              },
              {
                key: 'acknowledge',
                label: $t('operations.alert.acknowledge'),
                access: 'monitor:alert:acknowledge',
                visible: Boolean(canAcknowledgeAlertIncident(record.status)),
                run: () => acknowledge(record),
              },
              {
                key: 'resolve',
                label: $t('operations.alert.resolve'),
                access: 'monitor:alert:resolve',
                visible: Boolean(canResolveAlertIncident(record.status)),
                run: () => resolve(record),
              },
            ]"
          />
        </template>
      </a-table>

      <a-drawer
        v-model:open="detailOpen"
        :title="$t('operations.alert.incidentDetail')"
        :width="720"
      >
        <template v-if="detail">
          <a-descriptions bordered :column="2" size="small">
            <a-descriptions-item :label="$t('operations.alert.rule')">
              {{ detail.ruleName }}
            </a-descriptions-item>
            <a-descriptions-item :label="$t('operations.common.status')">
              <a-tag :color="alertIncidentStatusColor(detail.status)">
                {{ alertIncidentStatusLabel(detail.status) }}
              </a-tag>
            </a-descriptions-item>
            <a-descriptions-item :label="$t('operations.alert.metric')">
              {{ alertMetricLabel(detail.metric) }}
            </a-descriptions-item>
            <a-descriptions-item :label="$t('operations.alert.currentValue')">
              {{ detail.currentValue }}
            </a-descriptions-item>
            <a-descriptions-item :label="$t('operations.alert.summary')" :span="2">
              {{ detail.summary }}
            </a-descriptions-item>
            <a-descriptions-item :label="$t('operations.alert.startedAt')">
              {{ formatDateTime(detail.startedAt) }}
            </a-descriptions-item>
            <a-descriptions-item :label="$t('operations.alert.lastSeenAt')">
              {{ formatDateTime(detail.lastSeenAt) }}
            </a-descriptions-item>
          </a-descriptions>
          <a-divider>{{ $t('operations.alert.deliveryRecords') }}</a-divider>
          <a-table
            :scroll="{ x: 'max-content' }"
            :columns="deliveryColumns"
            :data-source="detail.deliveries"
            :pagination="false"
            row-key="id"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'kind'">
                {{ $t(`operations.alert.deliveryKinds.${record.kind}`) }}
              </template>
              <template v-else-if="column.dataIndex === 'channel'">
                {{ alertChannelLabel(record.channel) }}
              </template>
              <a-tag v-else-if="column.dataIndex === 'status'" :color="statusColor(record.status)">
                {{ statusText(record.status) }}
              </a-tag>
            </template>
          </a-table>
        </template>
      </a-drawer>
    </div>
  </BusinessDataView>
</template>
