<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  clearInboxApi,
  dismissInboxItemApi,
  getInboxApi,
  markAllInboxReadApi,
  markInboxReadApi,
  type NoticeApi,
} from '#/api/system/notice';
import { $t } from '#/locales';

defineOptions({ name: 'Inbox' });

const loading = ref(false);
const inboxFilter = ref<'all' | 'unread'>('all');
const items = ref<NoticeApi.InboxItem[]>([]);
const unreadCount = ref(0);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });

async function loadData() {
  loading.value = true;
  try {
    const data = await getInboxApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      unreadOnly: inboxFilter.value === 'unread',
    });
    items.value = data.items;
    pagination.total = data.total;
    unreadCount.value = data.unreadCount;
  } finally {
    loading.value = false;
  }
}

function handleInboxFilterChange(value: number | string) {
  inboxFilter.value = value === 'unread' ? 'unread' : 'all';
  pagination.current = 1;
  loadData();
}

async function markRead(item: NoticeApi.InboxItem) {
  await markInboxReadApi(item.id);
  await loadData();
}

async function markAllRead() {
  await markAllInboxReadApi();
  message.success($t('core.inbox.allMarkedRead'));
  await loadData();
}

async function dismiss(item: NoticeApi.InboxItem) {
  await dismissInboxItemApi(item.id);
  await loadData();
}

function clearAll() {
  Modal.confirm({
    title: $t('core.inbox.clearTitle'),
    content: $t('core.inbox.clearConfirm'),
    async onOk() {
      await clearInboxApi();
      message.success($t('core.inbox.cleared'));
      await loadData();
    },
  });
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold">{{ $t('core.inbox.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">
          {{ $t('core.inbox.unreadCount', { count: unreadCount }) }}
        </p>
      </div>
      <a-space>
        <a-button :disabled="unreadCount === 0" @click="markAllRead">
{{
          $t('core.inbox.markAllRead')
        }}
</a-button>
        <a-button danger :disabled="items.length === 0" @click="clearAll">
{{
          $t('core.inbox.clear')
        }}
</a-button>
      </a-space>
    </div>
    <a-card>
      <a-segmented
        class="mb-4"
        :options="[
          { label: $t('core.inbox.all'), value: 'all' },
          { label: $t('core.inbox.unread'), value: 'unread' },
        ]"
        :value="inboxFilter"
        @change="handleInboxFilterChange"
      />
      <a-list :data-source="items" :loading="loading" item-layout="vertical">
        <template #renderItem="{ item }">
          <a-list-item>
            <template #actions>
              <a-button v-if="!item.isRead" size="small" type="link" @click="markRead(item)">
                {{ $t('core.inbox.markRead') }}
              </a-button>
              <a-button danger size="small" type="link" @click="dismiss(item)">
{{
                $t('core.inbox.remove')
              }}
</a-button>
            </template>
            <a-list-item-meta>
              <template #title>
                <a-badge :dot="!item.isRead">
                  <span class="font-medium">{{ item.title }}</span>
                </a-badge>
              </template>
              <template #description>{{ item.createdAt }}</template>
            </a-list-item-meta>
            <p class="whitespace-pre-wrap text-sm leading-6">{{ item.content }}</p>
          </a-list-item>
        </template>
      </a-list>
      <a-pagination
        v-if="pagination.total > pagination.pageSize"
        v-model:current="pagination.current"
        v-model:page-size="pagination.pageSize"
        class="mt-4 text-right"
        :total="pagination.total"
        show-size-changer
        @change="loadData"
      />
    </a-card>
  </div>
</template>
