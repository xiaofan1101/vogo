<script lang="ts" setup>
import type { NotificationItem } from '@vben/layouts';

import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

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

const route = useRoute();
const router = useRouter();
// 点流程消息时才加载。
const FlowDetail = defineAsyncComponent(
  () => import('#/views/flow-center/components/instance-detail.vue'),
);
const flowInstanceId = ref('');
const flowOpen = ref(false);
function openFlow(id: string) {
  flowInstanceId.value = id;
  flowOpen.value = true;
}
// 机器人私信里的「查看流程」带着 ?flow=编号 进来。打开详情后去掉它：刷新页面不再弹出，同一条链接再点一次也还能打开。
watch(
  () => route.query.flow,
  (id) => {
    if (typeof id !== 'string' || !/^\d+$/.test(id)) return;
    openFlow(id);
    const query = { ...route.query };
    delete query.flow;
    void router.replace({ query });
  },
  { immediate: true },
);

const notifications = ref<NotificationItem[]>([]);
const unreadCount = ref(0);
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
    flowInstanceId: item.flowInstanceId,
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
  // 流程消息直接打开流程详情，在当前页面上就能办理。
  if (item.flowInstanceId) {
    openFlow(item.flowInstanceId);
    return;
  }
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
      <FlowDetail v-if="flowInstanceId" v-model:open="flowOpen" :id="flowInstanceId" />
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
