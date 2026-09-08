<script setup lang="ts">
import type { Recordable } from '@vben/types';

import type { VbenFormSchema } from '#/adapter/form';

import { computed, onMounted, ref } from 'vue';

import { ProfileBaseSetting } from '@vben/common-ui';
import { useUserStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { getUserInfoApi } from '#/api';
import { getCurrentUserProfileApi, updateCurrentUserProfileApi } from '#/api/system/user';
import { $t } from '#/locales';

defineOptions({ name: 'ProfileBase' });

const profileBaseSettingRef = ref();
const userStore = useUserStore();
const directoryManaged = ref(false);

const formSchema = computed((): VbenFormSchema[] => [
  {
    fieldName: 'username',
    component: 'Input',
    componentProps: { disabled: true },
    label: $t('core.profile.username'),
  },
  {
    fieldName: 'realName',
    component: 'Input',
    componentProps: {
      maxlength: 100,
      disabled: directoryManaged.value,
      placeholder: $t('core.profile.namePlaceholder'),
    },
    label: $t('core.profile.name'),
  },
  {
    fieldName: 'avatar',
    component: 'Input',
    componentProps: { maxlength: 500, placeholder: $t('core.profile.avatarPlaceholder') },
    label: $t('core.profile.avatar'),
  },
  {
    fieldName: 'email',
    component: 'Input',
    componentProps: {
      disabled: directoryManaged.value,
      placeholder: $t('core.profile.emailPlaceholder'),
    },
    label: $t('core.profile.email'),
  },
  {
    fieldName: 'phone',
    component: 'Input',
    componentProps: {
      maxlength: 32,
      disabled: directoryManaged.value,
      placeholder: $t('core.profile.phonePlaceholder'),
    },
    label: $t('core.profile.phone'),
  },
  {
    fieldName: 'gender',
    component: 'RadioGroup',
    componentProps: {
      options: [
        { label: $t('core.profile.private'), value: 0 },
        { label: $t('core.profile.male'), value: 1 },
        { label: $t('core.profile.female'), value: 2 },
      ],
    },
    label: $t('core.profile.gender'),
  },
]);

async function loadProfile() {
  const profile = await getCurrentUserProfileApi();
  directoryManaged.value = Boolean(profile.identitySourceId && profile.identitySourceId !== '0');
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
  message.success($t('core.profile.profileUpdated'));
}

onMounted(loadProfile);
</script>

<template>
  <a-alert
    v-if="directoryManaged"
    class="mb-4"
    type="info"
    :message="$t('identity.managedProfile')"
  />
  <ProfileBaseSetting
    ref="profileBaseSettingRef"
    class="w-full max-w-xl"
    :form-schema="formSchema"
    @submit="handleSubmit"
  />
</template>
