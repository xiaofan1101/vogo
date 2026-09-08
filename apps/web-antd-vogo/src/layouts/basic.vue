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
} from '#/api/notification-center/notice';
import { $t } from '#/locales';
import { useAuthStore } from '#/store';
import LoginForm from '#/views/_core/authentication/login.vue';

defineOptions({ name: 'BasicLayout' });

const notifications = ref<NotificationItem[]>([]);
const unreadCount = ref(0);
const router = useRouter();
const userStore = useUserStore();
const authStore = useAuthStore();
const accessStore = useAccessStore();
const { destroyWatermark, updateWatermark } = useWatermark();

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
  unreadCount.value = data.unreadCount;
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
let inboxRefreshTimer: number | undefined;
const reloadInbox = () => {
  void loadInbox().catch(() => {});
};

function startInboxStream() {
  inboxStreamController?.abort();
  inboxStreamController = new AbortController();
  const controller = inboxStreamController;
  subscribeInboxApi(loadInbox, controller.signal)
    .catch(() => {})
    .finally(() => {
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
  await router.push({ name: 'Inbox', query: { id: String(item.id) } });
}

onMounted(() => {
  window.addEventListener('vogo:inbox-changed', reloadInbox);
  inboxRefreshTimer = window.setInterval(reloadInbox, 30000);
  reloadInbox();
  startInboxStream();
});

onBeforeUnmount(() => {
  window.removeEventListener('vogo:inbox-changed', reloadInbox);
  if (inboxRefreshTimer) window.clearInterval(inboxRefreshTimer);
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
      <div class="relative" :aria-label="$t('core.inbox.unreadCount', { count: unreadCount })">
        <Notification
          :notifications="notifications"
          @clear="handleNoticeClear"
          @make-all="handleMakeAll"
          @on-click="handleNoticeClick"
          @read="(item) => item.id && markRead(item.id)"
          @remove="(item) => item.id && remove(item.id)"
          @view-all="router.push({ name: 'Inbox' })"
        />
        <span
          v-if="unreadCount > 0"
          class="pointer-events-none absolute -right-1 -top-1 min-w-4 rounded-full bg-destructive px-1 text-center text-[10px] leading-4 text-white"
          >{{ unreadCount > 99 ? '99+' : unreadCount }}</span>
      </div>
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
