<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type AccountLockApi,
  getAccountLockListApi,
  unlockAccountApi,
} from '#/api/system/account-lock';
import { $t } from '#/locales';

defineOptions({ name: 'AccountLockManagement' });

const loading = ref(false);
const items = ref<AccountLockApi.Item[]>([]);
const query = reactive({ username: '', status: 1 as number | undefined });
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });

const columns = computed(() => [
  { dataIndex: 'username', title: $t('system.texts.account') },
  { dataIndex: 'reason', title: $t('system.texts.lockReason') },
  { dataIndex: 'expiresAt', title: $t('system.texts.automaticUnlockTime'), width: 190 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 100 },
  { dataIndex: 'createdAt', title: $t('system.texts.lockedAt'), width: 190 },
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 100 },
]);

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
    title: $t('system.texts.unlockAccount'),
    content: $t('system.texts.unlockAccountArg0', { arg0: record.username }),
    async onOk() {
      await unlockAccountApi(record.id);
      message.success($t('system.texts.accountUnlocked'));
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
        <a-form-item :label="$t('system.texts.account')">
          <a-input
            v-model:value="query.username"
            allow-clear
            :placeholder="$t('system.texts.enterAnAccount')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.status')">
          <a-select v-model:value="query.status" allow-clear class="w-32">
            <a-select-option :value="1">{{ $t('system.texts.locked') }}</a-select-option>
            <a-select-option :value="2">{{ $t('system.texts.unlocked') }}</a-select-option>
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
            {{ $t('system.texts.search') }}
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
              {{ record.status === 1 ? $t('system.texts.locked') : $t('system.texts.unlocked') }}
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
              {{ $t('system.texts.unlock') }}
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
