<script lang="ts" setup>
import type { OnlineApi } from '#/api/monitor/online';

import { computed, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';

import { useIntervalFn, useNow } from '@vueuse/core';
import { message, Modal } from 'ant-design-vue';

import { getOnlineListApi, kickOnlineUserApi } from '#/api/monitor/online';
import BusinessDataView from '#/components/business-data-view.vue';
import ListRefreshButton from '#/components/list-refresh-button.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

import { formatUptime } from '../../monitor/format-uptime';

defineOptions({ name: 'OnlineUser' });

const loading = ref(false);
const dataSource = ref<(OnlineApi.Item & { rowIndex: number })[]>([]);
const accountCount = computed(() => new Set(dataSource.value.map((row) => row.userId)).size);
const now = useNow({ scheduler: (callback) => useIntervalFn(callback, 60_000) });

function loginDuration(loginTime: string) {
  const seconds = (now.value.getTime() - Date.parse(loginTime)) / 1000;
  return Number.isFinite(seconds) ? formatUptime(Math.max(0, seconds)) : '—';
}

const columns = computed(() => [
  {
    dataIndex: 'username',
    fixed: 'left' as const,
    title: $t('monitor.online.username'),
    width: 110,
  },
  { dataIndex: 'realName', title: $t('system.texts.name'), width: 90 },
  { dataIndex: 'ip', title: $t('monitor.online.ip'), width: 124 },
  { dataIndex: 'location', title: $t('monitor.online.location'), width: 110 },
  { dataIndex: 'browser', title: $t('system.texts.browser'), width: 96 },
  { dataIndex: 'os', title: $t('system.texts.operatingSystem'), width: 90 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'loginTime',
    title: $t('monitor.online.loginTime'),
    width: LIST_WIDTH.dateTime,
  },
  {
    key: 'loginDuration',
    title: $t('monitor.online.duration'),
    customRender: ({ record }: { record: OnlineApi.Item }) => loginDuration(record.loginTime),
    width: 115,
  },
  // 部分语言的强退按钮较长，文字溢出会使固定列在横向滚到末端时偏移。
  ...(canKick.value ? [createActionColumn(1, 200)] : []),
]);

const { hasAccessByCodes } = useAccess();
const canKick = computed(() => hasAccessByCodes(['security:online:kick']));
const { clearSelection, handleBatchAction, loadingAction, rowSelection, selectedRows } =
  useTableBatchSelection<OnlineApi.Item>({ onSuccess: loadData });
// 勾选按会话，踢出按账号：同一账号的多条会话只提交一次。
const selectedUserIds = computed(() => [...new Set(selectedRows.value.map((row) => row.userId))]);
const batchActions = computed(() => [
  {
    key: 'kick',
    label: $t('monitor.online.batchKick'),
    danger: true,
    confirm: $t('monitor.online.batchKickConfirm', { count: selectedUserIds.value.length }),
    run: () => handleBatchAction(() => kickOnlineUserApi(selectedUserIds.value)),
  },
]);

async function loadData() {
  loading.value = true;
  try {
    const result = await getOnlineListApi();
    // 账号、登录秒数和出口 IP 都相同的两台设备也要能单独勾选。排序时保留本次响应的行号。
    dataSource.value = result.items.map((item, rowIndex) => ({ ...item, rowIndex }));
  } finally {
    loading.value = false;
  }
}

function handleKick(record: OnlineApi.Item) {
  Modal.confirm({
    content: $t('monitor.online.kickConfirm', { username: record.username }),
    title: $t('monitor.online.confirmKick'),
    async onOk() {
      await kickOnlineUserApi([record.userId]);
      clearSelection();
      message.success($t('monitor.common.operationSucceeded'));
      await loadData();
    },
  });
}

function refresh() {
  clearSelection();
  return loadData();
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <BusinessDataView fill :title="$t('monitor.online.title')">
    <template #titleExtra>
      <span class="text-sm font-normal text-muted-foreground">
        {{ $t('monitor.online.summary', { accounts: accountCount, sessions: dataSource.length }) }}
      </span>
    </template>
    <template #extra>
      <ListRefreshButton :loading="loading" @click="refresh" />
    </template>
    <template v-if="canKick" #batch>
      <TableBatchActions
        :actions="batchActions"
        :busy="loading"
        :loading-action="loadingAction"
        :selected-count="selectedRows.length"
        @clear="clearSelection"
      />
    </template>
    <a-table
      main-table
      data-field-resource="system:user"
      :local-sort="['username', 'loginTime']"
      :row-selection="canKick ? rowSelection : undefined"
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="false"
      row-key="rowIndex"
      size="middle"
    >
      <template #bodyCell="{ column, record }">
        <span v-if="column.dataIndex === 'ip'" dir="ltr">{{ record.ip }}</span>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'handleKick',
              label: $t('monitor.online.kick'),
              danger: true,
              run: () => handleKick(record),
            },
          ]"
        />
      </template>
    </a-table>
  </BusinessDataView>
</template>
