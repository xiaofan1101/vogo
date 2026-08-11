<script lang="ts" setup>
import { onMounted, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { getOnlineListApi, kickOnlineUserApi, type OnlineApi } from '#/api/monitor/online';

defineOptions({ name: 'OnlineUser' });

const loading = ref(false);
const dataSource = ref<OnlineApi.Item[]>([]);

const columns = [
  { dataIndex: 'username', title: '用户名' },
  { dataIndex: 'ip', title: '登录IP', width: 160 },
  { dataIndex: 'loginTime', title: '登录时间', width: 180 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 100 },
];

async function loadData() {
  loading.value = true;
  try {
    const result = await getOnlineListApi();
    dataSource.value = result.items;
  } finally {
    loading.value = false;
  }
}

function handleKick(record: OnlineApi.Item) {
  Modal.confirm({
    content: `确定要强退用户"${record.username}"吗？`,
    title: '确认强退',
    async onOk() {
      await kickOnlineUserApi(record.userId);
      message.success('操作成功');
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
        <span class="text-lg font-medium">在线用户</span>
        <a-button @click="loadData">刷新</a-button>
      </div>
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="false"
        row-key="userId"
        size="middle"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'action'">
            <a-button danger size="small" type="link" @click="handleKick(record)"> 强退 </a-button>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
