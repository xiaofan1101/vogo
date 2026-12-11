<script setup lang="ts">
import type { UserApi } from '#/api/system/user';

import { computed, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import { IconifyIcon } from '@vben/icons';

import { getCurrentUserProfileApi } from '#/api/system/user';
import { $t } from '#/locales';

import ProfileBase from './base-setting.vue';
import ProfileLockScreenSetting from './lock-screen-setting.vue';
import ProfileNotificationSetting from './notification-setting.vue';
import ProfilePasswordSetting from './password-setting.vue';
import ProfileSummary from './profile-summary.vue';
import ProfileSecuritySetting from './security-setting.vue';

defineOptions({ name: 'Profile' });

const route = useRoute();

/** 地址里可以直接指定的标签页：强制改密跳到 password，强制绑定二次验证跳到 security。 */
const LINKABLE_TABS = new Set(['password', 'security']);

function tabFromQuery(tab: unknown) {
  return typeof tab === 'string' && LINKABLE_TABS.has(tab) ? tab : undefined;
}

const tabsValue = ref<string>(tabFromQuery(route.query.tab) ?? 'basic');
const profile = ref<UserApi.Profile>();

const tabs = computed(() => [
  {
    description: $t('core.profile.basicDescription'),
    icon: 'lucide:user-round',
    label: $t('core.profile.basic'),
    value: 'basic',
  },
  {
    description: $t('core.profile.passwordDescription'),
    icon: 'lucide:key-round',
    label: $t('core.profile.passwordTab'),
    value: 'password',
  },
  {
    description: $t('core.profile.securityDescription'),
    icon: 'lucide:shield-check',
    label: $t('core.profile.securityTab'),
    value: 'security',
  },
  {
    description: $t('core.profile.noticeDescription'),
    icon: 'lucide:bell',
    label: $t('core.profile.newMessageAlerts'),
    value: 'notice',
  },
  {
    description: $t('core.profile.lockScreenDescription'),
    icon: 'lucide:lock-keyhole',
    label: $t('core.profile.lockScreenTab'),
    value: 'lockScreen',
  },
]);
const activeTab = computed(
  () => tabs.value.find((tab) => tab.value === tabsValue.value) ?? tabs.value[0],
);

async function loadProfile() {
  profile.value = await getCurrentUserProfileApi();
}

watch(
  () => route.query.tab,
  (tab) => {
    const linked = tabFromQuery(tab);
    if (linked) {
      tabsValue.value = linked;
    }
  },
);

onMounted(loadProfile);
</script>

<template>
  <!-- 两张卡片撑满内容区高度：切换页签时卡片大小不变，底边不跟着内容上下跳。 -->
  <div class="profile-page p-4">
    <aside class="profile-page__aside rounded-lg border bg-card">
      <ProfileSummary :profile="profile" />
      <nav class="border-t p-3" :aria-label="$t('core.profile.title')">
        <button
          v-for="tab in tabs"
          :key="tab.value"
          type="button"
          class="profile-page__nav-item"
          :class="{ 'profile-page__nav-item--active': tab.value === tabsValue }"
          :aria-current="tab.value === tabsValue ? 'page' : undefined"
          :data-test="`profile-tab-${tab.value}`"
          @click="tabsValue = tab.value"
        >
          <IconifyIcon :icon="tab.icon" class="size-4 flex-none" />
          <span>{{ tab.label }}</span>
        </button>
      </nav>
    </aside>
    <section class="flex min-w-0 flex-col rounded-lg border bg-card">
      <header class="border-b px-6 py-4">
        <h1 class="m-0 text-lg font-semibold">{{ activeTab?.label }}</h1>
        <p class="mb-0 mt-1 text-sm text-muted-foreground">{{ activeTab?.description }}</p>
      </header>
      <div class="flex-1 px-6 py-5">
        <ProfileBase v-if="tabsValue === 'basic'" :profile="profile" @saved="loadProfile" />
        <ProfilePasswordSetting v-if="tabsValue === 'password'" />
        <ProfileSecuritySetting v-if="tabsValue === 'security'" />
        <ProfileNotificationSetting v-if="tabsValue === 'notice'" />
        <ProfileLockScreenSetting v-if="tabsValue === 'lockScreen'" />
      </div>
    </section>
  </div>
</template>

<style scoped>
.profile-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
  align-items: start;
}

/* 宽屏左右并排时，两张卡片一样高并撑满内容区；窄屏上下排列时各自按内容高度。 */
@media (min-width: 1024px) {
  .profile-page {
    grid-template-columns: 320px minmax(0, 1fr);
    align-items: stretch;
    min-height: 100%;
  }
}

.profile-page__nav-item {
  display: flex;
  gap: 10px;
  align-items: center;
  width: 100%;
  height: 40px;
  padding: 0 12px;
  font-size: 14px;
  color: hsl(var(--foreground));
  text-align: start;
  cursor: pointer;
  background: none;
  border: 0;
  border-radius: 6px;
}

.profile-page__nav-item:hover {
  background: hsl(var(--accent));
}

.profile-page__nav-item:focus-visible {
  outline: 2px solid hsl(var(--primary));
  outline-offset: -2px;
}

.profile-page__nav-item--active,
.profile-page__nav-item--active:hover {
  color: hsl(var(--primary));
  background: hsl(var(--primary) / 12%);
}
</style>

<style>
/*
 * 页签内容高矮不一：滚动条一出一收，内容区就窄一截又宽回来。个人中心打开时给布局的滚动容器固定留出滚动条的位置，
 * 与撑满高度的列表页（BusinessDataView fill）同一种做法。
 */
[data-layout-region='scroll']:has(.profile-page) {
  scrollbar-gutter: stable;
}
</style>
