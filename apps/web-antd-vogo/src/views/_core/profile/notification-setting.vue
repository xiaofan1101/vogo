<script setup lang="ts">
import type { Recordable } from '@vben/types';

import { computed, onMounted, reactive } from 'vue';

import { ProfileNotificationSetting } from '@vben/common-ui';

import { message } from 'ant-design-vue';

import {
  getNotificationPreferencesApi,
  updateNotificationPreferencesApi,
  type UserApi,
} from '#/api/system/user';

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
    label: '账户安全',
    description: '密码修改、登录异常等账户安全消息提醒',
  },
  {
    value: preferences.systemMessage,
    fieldName: 'systemMessage',
    label: '系统消息',
    description: '系统通知和公告消息提醒',
  },
  {
    value: preferences.todoTask,
    fieldName: 'todoTask',
    label: '待办任务',
    description: '待处理任务状态变更提醒',
  },
]);

async function loadPreferences() {
  Object.assign(preferences, await getNotificationPreferencesApi());
}

async function handleChange({ fieldName, value }: Recordable<any>) {
  const key = fieldName as keyof UserApi.NotificationPreferences;
  const previous = preferences[key];
  preferences[key] = Boolean(value);
  try {
    await updateNotificationPreferencesApi({ ...preferences });
    message.success('通知偏好已更新');
  } catch (error) {
    preferences[key] = previous;
    throw error;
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
