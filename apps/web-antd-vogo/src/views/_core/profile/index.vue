<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import { Profile } from '@vben/common-ui';
import { useUserStore } from '@vben/stores';

import { $t } from '#/locales';

import ProfileBase from './base-setting.vue';
import ProfileLockScreenSetting from './lock-screen-setting.vue';
import ProfileNotificationSetting from './notification-setting.vue';
import ProfilePasswordSetting from './password-setting.vue';
import ProfileSecuritySetting from './security-setting.vue';

const userStore = useUserStore();
const route = useRoute();

/** 地址里可以直接指定的标签页：强制改密跳到 password，强制绑定二次验证跳到 security。 */
const LINKABLE_TABS = new Set(['password', 'security']);

function tabFromQuery(tab: unknown) {
  return typeof tab === 'string' && LINKABLE_TABS.has(tab) ? tab : undefined;
}

const tabsValue = ref<string>(tabFromQuery(route.query.tab) ?? 'basic');

const tabs = computed(() => [
  {
    label: $t('core.profile.basic'),
    value: 'basic',
  },
  {
    label: $t('core.profile.passwordTab'),
    value: 'password',
  },
  {
    label: $t('core.profile.securityTab'),
    value: 'security',
  },
  {
    label: $t('core.profile.newMessageAlerts'),
    value: 'notice',
  },
  {
    label: $t('core.profile.lockScreenTab'),
    value: 'lockScreen',
  },
]);

watch(
  () => route.query.tab,
  (tab) => {
    const linked = tabFromQuery(tab);
    if (linked) {
      tabsValue.value = linked;
    }
  },
);
</script>
<template>
  <Profile
    v-model:model-value="tabsValue"
    :title="$t('core.profile.title')"
    :user-info="userStore.userInfo"
    :tabs="tabs"
  >
    <template #content>
      <ProfileBase v-if="tabsValue === 'basic'" />
      <ProfilePasswordSetting v-if="tabsValue === 'password'" />
      <ProfileSecuritySetting v-if="tabsValue === 'security'" />
      <ProfileNotificationSetting v-if="tabsValue === 'notice'" />
      <ProfileLockScreenSetting v-if="tabsValue === 'lockScreen'" />
    </template>
  </Profile>
</template>
