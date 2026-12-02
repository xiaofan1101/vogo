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

const userStore = useUserStore();
const route = useRoute();

const tabsValue = ref<string>(route.query.tab === 'password' ? 'password' : 'basic');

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
    if (tab === 'password') {
      tabsValue.value = 'password';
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
      <ProfileNotificationSetting v-if="tabsValue === 'notice'" />
      <ProfileLockScreenSetting v-if="tabsValue === 'lockScreen'" />
    </template>
  </Profile>
</template>
