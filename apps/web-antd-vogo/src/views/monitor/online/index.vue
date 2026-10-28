<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { getOnlineListApi, kickOnlineUserApi, type OnlineApi } from '#/api/monitor/online';
import { $t } from '#/locales';

defineOptions({ name: 'OnlineUser' });

const loading = ref(false);
const dataSource = ref<OnlineApi.Item[]>([]);

const columns = computed(() => [
  { dataIndex: 'username', title: $t('monitor.online.username'), width: 180 },
  { dataIndex: 'ip', title: $t('monitor.online.ip'), width: 160 },
  { dataIndex: 'loginTime', title: $t('monitor.online.loginTime'), width: 180 },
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
  <div class="p-4">
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">{{ $t('monitor.online.title') }}</span>
        <a-button @click="loadData">{{ $t('common.refresh') }}</a-button>
      </div>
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
    </a-card>
  </div>
</template>
