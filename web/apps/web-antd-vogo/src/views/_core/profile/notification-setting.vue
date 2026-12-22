<script setup lang="ts">
import type { Recordable } from '@vben/types';

import type { UserApi } from '#/api/system/user';

import { computed, onMounted, reactive } from 'vue';

import { ProfileNotificationSetting } from '@vben/common-ui';

import { message } from 'ant-design-vue';

import { getNotificationPreferencesApi, updateNotificationPreferencesApi } from '#/api/system/user';
import { $t } from '#/locales';
import { StepUpInterrupted } from '#/utils/response-error-code';

defineOptions({ name: 'ProfileNotificationSetting' });

const preferences = reactive<UserApi.NotificationPreferences>({
  accountSecurity: true,
  systemMessage: true,
  todoTask: true,
});

const formSchema = computed(() => [
  {
    value: preferences.accountSecurity,
    fieldName: 'accountSecurity',
    label: $t('core.profile.accountSecurity'),
    description: $t('core.profile.accountSecurityDescription'),
  },
  {
    value: preferences.systemMessage,
    fieldName: 'systemMessage',
    label: $t('core.profile.systemMessage'),
    description: $t('core.profile.systemMessageDescription'),
  },
  {
    value: preferences.todoTask,
    fieldName: 'todoTask',
    label: $t('core.profile.todo'),
    description: $t('core.profile.todoDescription'),
  },
]);

async function loadPreferences() {
  Object.assign(preferences, await getNotificationPreferencesApi());
}

async function handleChange({ fieldName, value }: Recordable<unknown>) {
  const key = String(fieldName) as keyof UserApi.NotificationPreferences;
  const previous = preferences[key];
  preferences[key] = Boolean(value);
  try {
    await updateNotificationPreferencesApi({ ...preferences });
    message.success($t('core.profile.notificationUpdated'));
  } catch (error) {
    preferences[key] = previous;
    if (!(error instanceof StepUpInterrupted)) throw error;
  }
}

onMounted(loadPreferences);
</script>

<template>
  <ProfileNotificationSetting
    class="w-full max-w-2xl"
    :form-schema="formSchema"
    @change="handleChange"
  />
</template>
