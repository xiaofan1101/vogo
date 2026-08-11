<script lang="ts" setup>
import type { NotificationItem } from '@vben/layouts';

import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { AuthenticationLoginExpiredModal } from '@vben/common-ui';
import { useWatermark } from '@vben/hooks';
import { BasicLayout, LockScreen, Notification, UserDropdown } from '@vben/layouts';
import { preferences } from '@vben/preferences';
import { useAccessStore, useUserStore } from '@vben/stores';

import {
  clearInboxApi,
  dismissInboxItemApi,
  getInboxApi,
  markAllInboxReadApi,
  markInboxReadApi,
  subscribeInboxApi,
} from '#/api/system/notice';
import { $t } from '#/locales';
import { useAuthStore } from '#/store';
import LoginForm from '#/views/_core/authentication/login.vue';

defineOptions({ name: 'BasicLayout' });

const notifications = ref<NotificationItem[]>([]);
const router = useRouter();
const userStore = useUserStore();
const authStore = useAuthStore();
const accessStore = useAccessStore();
const { destroyWatermark, updateWatermark } = useWatermark();
const showDot = computed(() => notifications.value.some((item) => !item.isRead));

const menus = computed(() => [
  {
    handler: () => router.push({ name: 'Profile' }),
    icon: 'lucide:user',
    text: $t('page.auth.profile'),
  },
]);

const avatar = computed(() => userStore.userInfo?.avatar || preferences.app.defaultAvatar);

async function loadInbox() {
  const data = await getInboxApi({ page: 1, pageSize: 20 });
  notifications.value = data.items.map((item) => ({
    id: item.id,
    avatar: avatar.value,
    date: item.createdAt,
    isRead: item.isRead,
    message: item.content,
    title: item.title,
  }));
}

let inboxStreamController: AbortController | undefined;
let reconnectTimer: number | undefined;

function startInboxStream() {
  inboxStreamController?.abort();
  inboxStreamController = new AbortController();
  const controller = inboxStreamController;
  subscribeInboxApi(loadInbox, controller.signal).catch(() => {
    if (!controller.signal.aborted) {
      reconnectTimer = window.setTimeout(startInboxStream, 3000);
    }
  });
}

async function handleLogout() {
  await authStore.logout(false);
}

async function handleNoticeClear() {
  await clearInboxApi();
  await loadInbox();
}

async function markRead(id: number | string) {
  await markInboxReadApi(String(id));
  await loadInbox();
}

async function remove(id: number | string) {
  await dismissInboxItemApi(String(id));
  await loadInbox();
}

async function handleMakeAll() {
  await markAllInboxReadApi();
  await loadInbox();
}

async function handleNoticeClick(item: NotificationItem) {
  if (!item.isRead) await markRead(item.id);
  await router.push({ name: 'Inbox' });
}

onMounted(async () => {
  await loadInbox();
  startInboxStream();
});

onBeforeUnmount(() => {
  inboxStreamController?.abort();
  if (reconnectTimer) window.clearTimeout(reconnectTimer);
});

watch(
  () => ({
    enable: preferences.app.watermark,
    content: preferences.app.watermarkContent,
  }),
  async ({ enable, content }) => {
    if (enable) {
      await updateWatermark({
        content: content || `${userStore.userInfo?.username} - ${userStore.userInfo?.realName}`,
      });
    } else {
      destroyWatermark();
    }
  },
  { immediate: true },
);
</script>

<template>
  <BasicLayout @clear-preferences-and-logout="handleLogout" @logout="handleLogout">
    <template #user-dropdown>
      <UserDropdown
        :avatar
        :text="userStore.userInfo?.realName"
        :description="userStore.userInfo?.username"
        :menus
        @logout="handleLogout"
      />
    </template>
    <template #notification>
      <Notification
        :dot="showDot"
        :notifications="notifications"
        @clear="handleNoticeClear"
        @make-all="handleMakeAll"
        @on-click="handleNoticeClick"
        @read="(item) => item.id && markRead(item.id)"
        @remove="(item) => item.id && remove(item.id)"
        @view-all="router.push({ name: 'Inbox' })"
      />
    </template>
    <template #extra>
      <AuthenticationLoginExpiredModal v-model:open="accessStore.loginExpired" :avatar>
        <LoginForm />
      </AuthenticationLoginExpiredModal>
    </template>
    <template #lock-screen>
      <LockScreen :avatar @to-login="handleLogout" />
    </template>
  </BasicLayout>
</template>
