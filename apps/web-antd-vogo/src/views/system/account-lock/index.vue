<script lang="ts" setup>
import { onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type AccountLockApi,
  getAccountLockListApi,
  unlockAccountApi,
} from '#/api/system/account-lock';

defineOptions({ name: 'AccountLockManagement' });

const loading = ref(false);
const items = ref<AccountLockApi.Item[]>([]);
const query = reactive({ username: '', status: 1 as number | undefined });
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });

const columns = [
  { dataIndex: 'username', title: '账号' },
  { dataIndex: 'reason', title: '锁定原因' },
  { dataIndex: 'expiresAt', title: '自动解锁时间', width: 190 },
  { dataIndex: 'status', title: '状态', width: 100 },
  { dataIndex: 'createdAt', title: '锁定时间', width: 190 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 100 },
];

async function loadData() {
  loading.value = true;
  try {
    const result = await getAccountLockListApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: query.status,
      username: query.username || undefined,
    });
    items.value = result.items;
    pagination.total = result.total;
  } finally {
    loading.value = false;
  }
}

function handleUnlock(record: AccountLockApi.Item) {
  Modal.confirm({
    title: '解除账号锁定',
    content: `确定解除账号“${record.username}”的锁定吗？`,
    async onOk() {
      await unlockAccountApi(record.id);
      message.success('账号锁定已解除');
      await loadData();
    },
  });
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="账号">
          <a-input v-model:value="query.username" allow-clear placeholder="请输入账号" />
        </a-form-item>
        <a-form-item label="状态">
          <a-select v-model:value="query.status" allow-clear class="w-32">
            <a-select-option :value="1">锁定中</a-select-option>
            <a-select-option :value="2">已解除</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button
            type="primary"
            @click="
              pagination.current = 1;
              loadData();
            "
          >
            查询
          </a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card>
      <a-table
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        @change="
          (page: any) => {
            pagination.current = page.current;
            pagination.pageSize = page.pageSize;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 1 ? 'red' : 'default'">
              {{ record.status === 1 ? '锁定中' : '已解除' }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button
              v-access:code="'system:account-lock:unlock'"
              v-if="record.status === 1"
              size="small"
              type="link"
              @click="handleUnlock(record)"
            >
              解除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
