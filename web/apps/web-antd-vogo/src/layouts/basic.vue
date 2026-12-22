<script lang="ts" setup>
import type { NotificationItem } from '@vben/layouts';

import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { AuthenticationLoginExpiredModal } from '@vben/common-ui';
import { useWatermark } from '@vben/hooks';
import { BasicLayout, LockScreen, Notification, UserDropdown } from '@vben/layouts';
import { preferences } from '@vben/preferences';
import { useAccessStore, useUserStore } from '@vben/stores';
import { formatDateTime } from '@vben/utils';

import { Modal } from 'ant-design-vue';

import { unlockScreenApi } from '#/api/core/auth';
import { getLockScreenPreferencesApi } from '#/api/core/lock-screen';
import { createInboxStreamLoop } from '#/api/notification-center/inbox-stream';
import {
  clearInboxApi,
  dismissInboxItemApi,
  getInboxApi,
  markAllInboxReadApi,
  markInboxReadApi,
  notifyInboxChanged,
  subscribeInboxApi,
} from '#/api/notification-center/notice';
import { $t } from '#/locales';
import { useAuthStore } from '#/store';
import LoginForm from '#/views/_core/authentication/login.vue';

import { autoLockMinutes, useAutoLock } from './auto-lock';
import { useAvatarRefresh } from './avatar-refresh';
import EncryptionNotice from './encryption-notice.vue';
import { useLockScreenBackground } from './lock-screen-background';
import MaintenanceNotice from './maintenance-notice.vue';

defineOptions({ name: 'BasicLayout' });

const notifications = ref<NotificationItem[]>([]);
const unreadCount = ref(0);
const router = useRouter();
const userStore = useUserStore();
const authStore = useAuthStore();
const accessStore = useAccessStore();
const { destroyWatermark, updateWatermark } = useWatermark();
const lockScreenBackground = useLockScreenBackground(() => accessStore.isLockScreen);
useAvatarRefresh();
useAutoLock({
  // 关闭了锁屏功能时不自动锁屏。
  minutes: computed(() => (preferences.widget.lockScreen ? autoLockMinutes.value : 0)),
  isLocked: () => accessStore.isLockScreen,
  lock: () => accessStore.lockScreen(),
});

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
    date: formatDateTime(item.createdAt),
    isRead: item.isRead,
    message: item.content,
    title: item.title,
  }));
}

let inboxRefreshTimer: number | undefined;
const reloadInbox = () => loadInbox().catch(() => {});

// 推送被拒绝或断开后按退避策略重连；会话失效时停止，重新登录后再连。
const inboxStream = createInboxStreamLoop((onReady, signal) =>
  subscribeInboxApi(reloadInbox, signal, onReady),
);

async function handleLogout() {
  await authStore.logout(false);
}

/** 清掉的是整个收件箱，不只是铃铛里列出的这些，而且不能恢复。 */
function handleNoticeClear() {
  Modal.confirm({
    title: $t('core.inbox.clearTitle'),
    content: $t('core.inbox.clearConfirm'),
    async onOk() {
      await clearInboxApi();
      notifyInboxChanged();
    },
  });
}

async function markRead(id: number | string) {
  await markInboxReadApi(String(id));
  notifyInboxChanged();
}

async function remove(id: number | string) {
  await dismissInboxItemApi([String(id)]);
  notifyInboxChanged();
}

async function handleMakeAll() {
  await markAllInboxReadApi();
  notifyInboxChanged();
}

async function handleNoticeClick(item: NotificationItem) {
  if (!item.isRead) await markRead(item.id);
  await router.push({ name: 'Inbox', query: { id: String(item.id) } });
}

onMounted(() => {
  window.addEventListener('vogo:inbox-changed', reloadInbox);
  inboxRefreshTimer = window.setInterval(reloadInbox, 30_000);
  reloadInbox();
  inboxStream.start();
  // 读取失败时不自动锁屏，请求层已提示错误。
  getLockScreenPreferencesApi()
    .then((data) => {
      autoLockMinutes.value = data.autoLock.minutes;
    })
    .catch(() => {});
});

onBeforeUnmount(() => {
  window.removeEventListener('vogo:inbox-changed', reloadInbox);
  if (inboxRefreshTimer) window.clearInterval(inboxRefreshTimer);
  inboxStream.stop();
  autoLockMinutes.value = 0;
});

watch(
  () => accessStore.browserSession,
  (session) => {
    if (session && inboxStream.isHalted()) inboxStream.start();
  },
);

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
    <!-- 维护中时顶部正中显示「维护中」（组件自己固定在顶栏中间）；平台未配置加密主密钥时在顶栏右侧第一个位置提示并带跳转。 -->
    <template #header-right-0>
      <MaintenanceNotice />
      <EncryptionNotice />
    </template>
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
          class="pointer-events-none absolute -end-1 -top-1 min-w-4 rounded-full bg-destructive px-1 text-center text-[10px] leading-4 text-white"
          >{{ unreadCount > 99 ? '99+' : unreadCount }}</span
        >
      </div>
    </template>
    <template #extra>
      <AuthenticationLoginExpiredModal v-model:open="accessStore.loginExpired" :avatar>
        <LoginForm />
      </AuthenticationLoginExpiredModal>
    </template>
    <template #lock-screen>
      <LockScreen
        :avatar
        :background="lockScreenBackground"
        :unlock="unlockScreenApi"
        @to-login="handleLogout"
      />
    </template>
  </BasicLayout>
</template>
