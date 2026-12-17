<script lang="ts" setup>
import type { OnlineApi } from '#/api/monitor/online';

import { computed, onMounted, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { getOnlineListApi, kickOnlineUserApi } from '#/api/monitor/online';
import BusinessDataView from '#/components/business-data-view.vue';
import ListRefreshButton from '#/components/list-refresh-button.vue';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';

defineOptions({ name: 'OnlineUser' });

const loading = ref(false);
const dataSource = ref<OnlineApi.Item[]>([]);

const columns = computed(() => [
  { dataIndex: 'username', title: $t('monitor.online.username'), width: 180 },
  { dataIndex: 'ip', title: $t('monitor.online.ip'), width: 160 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'loginTime',
    title: $t('monitor.online.loginTime'),
    width: 180,
  },
  { fixed: 'right' as const, key: 'action', title: $t('monitor.common.actions'), width: 100 },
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
      await kickOnlineUserApi(record.userId);
      message.success($t('monitor.common.operationSucceeded'));
      await loadData();
    },
  });
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <BusinessDataView :title="$t('monitor.online.title')">
    <template #extra>
      <ListRefreshButton :loading="loading" @click="loadData" />
    </template>
    <a-table
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="false"
      :row-key="onlineRowKey"
      size="middle"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'action'">
          <a-button danger size="small" type="link" @click="handleKick(record)">
            {{ $t('monitor.online.kick') }}
          </a-button>
        </template>
      </template>
    </a-table>
  </BusinessDataView>
</template>
