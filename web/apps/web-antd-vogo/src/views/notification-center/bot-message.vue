<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { BotMessage, BotMessageStatus, BotPlatform } from '#/api/bot';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import { botPlatforms, getBotMessagesApi, retryBotMessagesApi } from '#/api/bot';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { setFilterDateRange } from '#/utils/list-filters';

defineOptions({ name: 'BotMessages' });

const RETRY_CODE = 'bot:message:retry';
const statuses: BotMessageStatus[] = ['queued', 'sending', 'sent', 'failed', 'cancelled'];
const statusColors: Partial<Record<BotMessageStatus, string>> = { failed: 'red', sent: 'green' };

const { hasAccessByCodes } = useAccess();
const items = ref<BotMessage[]>([]);
const loading = ref(false);
const filters = reactive<{ platform?: BotPlatform; status?: BotMessageStatus }>({});
const range = ref<[string, string]>();
const listTotal = useListTotal();
const pagination = reactive({ current: 1, pageSize: 20, showTotal: listTotal.text, total: 0 });

const columns = computed(() => [
  { fixed: 'left' as const, dataIndex: 'title', title: $t('bot.messageTitle'), width: 240 },
  { key: 'source', title: $t('bot.source'), width: 120 },
  { key: 'platform', title: $t('bot.platform'), width: 120 },
  { dataIndex: 'receiverName', title: $t('bot.receiver'), width: 200 },
  { dataIndex: 'error', title: $t('bot.reason'), width: 280 },
  { align: 'right' as const, dataIndex: 'attempts', title: $t('bot.attempts'), width: 100 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'sentAt',
    title: $t('bot.sentAt'),
    width: LIST_WIDTH.dateTime,
  },
  { key: 'status', title: $t('bot.status'), width: 110 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('bot.createdAt'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(1),
]);
const canRetry = computed(() => hasAccessByCodes([RETRY_CODE]));
const { clearSelection, handleBatchAction, loadingAction, rowSelection, selectedIds } =
  useTableBatchSelection<BotMessage>({
    getCheckboxProps: (row) => ({ disabled: row.status !== 'failed' }),
    onSuccess: () => load(),
  });

async function load() {
  loading.value = true;
  const isCurrent = beginRequest();
  try {
    const times: { createdFrom?: string; createdTo?: string } = {};
    setFilterDateRange(times, 'createdFrom', 'createdTo', applied.value.range);
    const params = {
      page: pagination.current,
      pageSize: pagination.pageSize,
      ...applied.value.filters,
      ...times,
    };
    const data = await getBotMessagesApi(params);
    if (!isCurrent()) return;
    items.value = data.items ?? [];
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getBotMessagesApi({ ...params, exactTotal: true }, options),
    );
  } finally {
    if (isCurrent()) loading.value = false;
  }
}
const { applied, beginRequest, refresh, search } = useListQuery({
  clearSelection,
  filters: () => ({ filters, range: range.value }),
  load,
  pagination,
});
function reset() {
  filters.platform = undefined;
  filters.status = undefined;
  range.value = undefined;
  search();
}
function retry(record: BotMessage) {
  Modal.confirm({
    content: $t('bot.retryHint'),
    title: $t('bot.retry'),
    async onOk() {
      await retryBotMessagesApi([record.id]);
      message.success($t('bot.queuedAgain'));
      await refresh();
    },
  });
}
onMounted(load);
</script>

<template>
  <BusinessDataView :title="$t('bot.messagesTitle')">
    <template v-if="canRetry" #batch>
      <TableBatchActions
        :busy="loading"
        :loading-action="loadingAction"
        :selected-count="selectedIds.length"
        :actions="[
          {
            key: 'retry',
            label: $t('bot.retry'),
            run: () => handleBatchAction(retryBotMessagesApi),
          },
        ]"
        @clear="clearSelection"
      />
    </template>
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="$t('bot.platform')">
          <a-select
            v-model:value="filters.platform"
            allow-clear
            :placeholder="$t('listFilter.all')"
            style="width: 140px"
            :options="botPlatforms.map((value) => ({ label: $t(`bot.platforms.${value}`), value }))"
          />
        </a-form-item>
        <a-form-item :label="$t('bot.status')">
          <a-select
            v-model:value="filters.status"
            allow-clear
            :placeholder="$t('listFilter.all')"
            style="width: 140px"
            :options="statuses.map((value) => ({ label: $t(`bot.messageStatus.${value}`), value }))"
          />
        </a-form-item>
        <a-form-item :label="$t('bot.createdAt')">
          <HistoryRangePicker v-model:value="range" />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-alert class="mb-4" type="info" show-icon :message="$t('bot.messagesHint')" />
    <a-table
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="pagination"
      :row-selection="canRetry ? rowSelection : undefined"
      :scroll="{ x: 'max-content' }"
      row-key="id"
      @change="
        (page: TablePaginationConfig) => {
          pagination.current = page.current ?? 1;
          pagination.pageSize = page.pageSize ?? pagination.pageSize;
          load();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'source'">{{
          $t(`bot.sources.${record.sourceKind}`)
        }}</template>
        <template v-else-if="column.key === 'platform'">
          {{ $t(`bot.platforms.${record.platform}`) }}
        </template>
        <a-tag
          v-else-if="column.key === 'status'"
          :color="statusColors[record.status as BotMessageStatus] ?? 'default'"
        >
          {{ $t(`bot.messageStatus.${record.status}`) }}
        </a-tag>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'retry',
              label: $t('bot.retry'),
              access: RETRY_CODE,
              disabled: record.status !== 'failed',
              run: () => retry(record),
            },
          ]"
        />
      </template>
    </a-table>
  </BusinessDataView>
</template>
