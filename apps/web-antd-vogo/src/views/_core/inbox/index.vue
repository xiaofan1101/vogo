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
  message.success('全部消息已标记为已读');
  await loadData();
}

async function dismiss(item: NoticeApi.InboxItem) {
  await dismissInboxItemApi(item.id);
  await loadData();
}

function clearAll() {
  Modal.confirm({
    title: '清空消息',
    content: '确定清空当前收件箱中的全部消息吗？',
    async onOk() {
      await clearInboxApi();
      message.success('收件箱已清空');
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
        <h1 class="text-xl font-semibold">消息中心</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ unreadCount }} 条未读消息</p>
      </div>
      <a-space>
        <a-button :disabled="unreadCount === 0" @click="markAllRead">全部已读</a-button>
        <a-button danger :disabled="items.length === 0" @click="clearAll">清空</a-button>
      </a-space>
    </div>
    <a-card>
      <a-segmented
        class="mb-4"
        :options="[
          { label: '全部', value: 'all' },
          { label: '未读', value: 'unread' },
        ]"
        :value="inboxFilter"
        @change="handleInboxFilterChange"
      />
      <a-list :data-source="items" :loading="loading" item-layout="vertical">
        <template #renderItem="{ item }">
          <a-list-item>
            <template #actions>
              <a-button v-if="!item.isRead" size="small" type="link" @click="markRead(item)">
                标记已读
              </a-button>
              <a-button danger size="small" type="link" @click="dismiss(item)">移除</a-button>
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
