<script setup lang="ts">
import type { Recordable } from '@vben/types';

import type { VbenFormSchema } from '#/adapter/form';

import { computed, onMounted, ref } from 'vue';

import { ProfileBaseSetting } from '@vben/common-ui';
import { useUserStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { getUserInfoApi } from '#/api';
import { getCurrentUserProfileApi, updateCurrentUserProfileApi } from '#/api/system/user';

defineOptions({ name: 'ProfileBase' });

const profileBaseSettingRef = ref();
const userStore = useUserStore();

const formSchema = computed((): VbenFormSchema[] => [
  {
    fieldName: 'username',
    component: 'Input',
    componentProps: { disabled: true },
    label: '用户名',
  },
  {
    fieldName: 'realName',
    component: 'Input',
    componentProps: { maxlength: 100, placeholder: '请输入姓名' },
    label: '姓名',
  },
  {
    fieldName: 'avatar',
    component: 'Input',
    componentProps: { maxlength: 500, placeholder: '请输入头像地址' },
    label: '头像',
  },
  {
    fieldName: 'email',
    component: 'Input',
    componentProps: { placeholder: '请输入邮箱' },
    label: '邮箱',
  },
  {
    fieldName: 'phone',
    component: 'Input',
    componentProps: { maxlength: 32, placeholder: '请输入手机号' },
    label: '手机号',
  },
  {
    fieldName: 'gender',
    component: 'RadioGroup',
    componentProps: {
      options: [
        { label: '保密', value: 0 },
        { label: '男', value: 1 },
        { label: '女', value: 2 },
      ],
    },
    label: '性别',
  },
]);

async function loadProfile() {
  const profile = await getCurrentUserProfileApi();
  await profileBaseSettingRef.value?.getFormApi().setValues(profile);
}

async function handleSubmit(values: Recordable<any>) {
  await updateCurrentUserProfileApi({
    avatar: values.avatar || '',
    email: values.email || '',
    gender: values.gender ?? 0,
    phone: values.phone || '',
    realName: values.realName || '',
  });
  userStore.setUserInfo(await getUserInfoApi());
  message.success('个人资料已更新');
}

onMounted(loadProfile);
</script>

<template>
  <ProfileBaseSetting
    ref="profileBaseSettingRef"
    class="w-full max-w-xl"
    :form-schema="formSchema"
    @submit="handleSubmit"
  />
</template>
