<script lang="ts" setup>
import type { OnlineApi } from '#/api/monitor/online';

import { computed, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';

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

defineOptions({ name: 'OnlineUser' });

const loading = ref(false);
const dataSource = ref<OnlineApi.Item[]>([]);

const columns = computed(() => [
  { dataIndex: 'username', title: $t('monitor.online.username'), width: LIST_WIDTH.username },
  { dataIndex: 'ip', title: $t('monitor.online.ip'), width: LIST_WIDTH.ip },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'loginTime',
    title: $t('monitor.online.loginTime'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(1),
]);

const { hasAccessByCodes } = useAccess();
const canKick = computed(() => hasAccessByCodes(['monitor:online:kick']));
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
    dataSource.value = result.items;
  } finally {
    loading.value = false;
  }
}

// One account can be online on several devices, so each session row needs its own key.
function onlineRowKey(record: OnlineApi.Item) {
  return [record.userId, record.loginTime, record.ip].join('|');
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
      :local-sort="['username', 'loginTime']"
      :row-selection="canKick ? rowSelection : undefined"
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="false"
      :row-key="onlineRowKey"
      size="middle"
    >
      <template #bodyCell="{ column, record }">
        <TableRowActions
          v-if="column.key === 'action'"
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
