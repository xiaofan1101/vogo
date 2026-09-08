<script setup lang="ts">
import type {
  DeliveryRecord,
  DeliveryStatus,
  NotificationChannel,
} from '#/api/notification-center';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  getNotificationDeliveriesApi,
  notificationChannels,
  retryNotificationDeliveryApi,
} from '#/api/notification-center';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import { $t } from '#/locales';
defineOptions({ name: 'NotificationDeliveries' });
const t = (key: string) => $t(`notification-center.${key}`);
const { hasAccessByCodes } = useAccess();
const items = ref<DeliveryRecord[]>([]);
const loading = ref(false);
const filters = reactive<{
  channel?: NotificationChannel;
  keyword: string;
  status?: DeliveryStatus;
}>({ keyword: '' });
const range = ref<[string, string]>();
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showSizeChanger: true });
const statuses: DeliveryStatus[] = ['queued', 'sending', 'sent', 'failed', 'unknown', 'cancelled'];
const columns = computed(() => [
  { title: t('subject'), dataIndex: 'title', key: 'title', width: 240 },
  { title: t('recipient'), dataIndex: 'userName', key: 'userName', width: 140 },
  { title: t('address'), dataIndex: 'receiverMasked', key: 'receiverMasked', width: 180 },
  { title: t('channel'), dataIndex: 'channel', key: 'channel', width: 110 },
  { title: t('sentAt'), dataIndex: 'sentAt', key: 'sentAt', width: 180 },
  { title: t('attempts'), dataIndex: 'attempts', key: 'attempts', width: 100 },
  { title: t('error'), dataIndex: 'error', key: 'error', width: 240 },
  { title: t('status'), key: 'status', width: 120 },
  { title: t('createdAt'), dataIndex: 'createdAt', width: 180 },
  { title: t('actions'), key: 'action', width: 100, fixed: 'right' as const },
]);
async function load() {
  loading.value = true;
  try {
    const data = await getNotificationDeliveriesApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      ...filters,
      createdFrom: range.value?.[0],
      createdTo: range.value?.[1],
    });
    items.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}
function search() {
  pagination.current = 1;
  void load();
}
function reset() {
  filters.keyword = '';
  filters.channel = undefined;
  filters.status = undefined;
  range.value = undefined;
  search();
}
function retry(record: DeliveryRecord) {
  Modal.confirm({
    title: t('retryTitle'),
    content: t('retryHint'),
    async onOk() {
      await retryNotificationDeliveryApi(record.id);
      message.success(t('queuedAgain'));
      await load();
    },
  });
}
onMounted(load);
</script>
<template>
  <section class="m-4 rounded-lg border bg-card">
    <header class="flex items-center justify-between border-b px-5 py-4">
      <h1 class="m-0 text-lg font-semibold">{{ t('deliveryTitle') }}</h1>
    </header>
    <div class="px-5 pb-5">
      <ListPageToolbar class="py-4">
        <template #search>
          <a-form layout="inline" @submit.prevent="search">
            <a-form-item :label="t('keyword')">
              <a-input
                v-model:value="filters.keyword"
                allow-clear
                :placeholder="t('searchDeliveries')"
              />
            </a-form-item>
            <a-form-item :label="t('channel')">
              <a-select
                v-model:value="filters.channel"
                allow-clear
                :placeholder="t('channel')"
                :style="{ width: '130px' }"
                :options="
                  notificationChannels
                    .filter((channel) => channel !== 'inbox')
                    .map((value) => ({ value, label: t(value) }))
                "
              />
            </a-form-item>
            <a-form-item :label="t('status')">
              <a-select
                v-model:value="filters.status"
                allow-clear
                :placeholder="t('status')"
                :style="{ width: '140px' }"
                :options="statuses.map((value) => ({ value, label: t(value) }))"
              />
            </a-form-item>
            <a-form-item :label="t('createdAt')">
              <HistoryRangePicker v-model:value="range" />
            </a-form-item>
            <a-form-item>
              <a-space>
                <a-button type="primary" html-type="submit">{{ t('search') }}</a-button><a-button @click="reset">{{ t('reset') }}</a-button>
              </a-space>
            </a-form-item>
          </a-form>
</template><template #actions>
          <a-button :loading="loading" @click="load">{{ t('refresh') }}</a-button>
        </template>
      </ListPageToolbar>
      <a-alert class="mb-4" type="info" show-icon :message="t('deliveryHint')" />
      <a-table
        size="middle"
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="pagination"
        :scroll="{ x: 1590 }"
        row-key="id"
        @change="
          (page: any) => {
            pagination.current = page.current;
            pagination.pageSize = page.pageSize;
            load();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'channel'">{{ t(record.channel) }}</template>
          <template v-else-if="column.key === 'status'">
            <a-tag
              :color="
                record.status === 'sent'
                  ? 'green'
                  : record.status === 'failed'
                    ? 'red'
                    : record.status === 'unknown'
                      ? 'orange'
                      : 'default'
              "
            >
              {{ t(record.status) }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button
              v-if="hasAccessByCodes(['notification:delivery:retry'])"
              type="link"
              size="small"
              :disabled="record.status !== 'failed'"
              @click="retry(record)"
            >
              {{ t('retry') }}
            </a-button>
          </template>
        </template>
      </a-table>
    </div>
  </section>
</template>
