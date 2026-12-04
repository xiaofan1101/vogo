<script setup lang="ts">
import type { Recordable } from '@vben/types';

import type { VbenFormSchema } from '#/adapter/form';

import { computed, onMounted, ref } from 'vue';

import { ProfilePasswordSetting, z } from '@vben/common-ui';
import { useUserStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { changeCurrentUserPasswordApi, getCurrentUserProfileApi } from '#/api/system/user';
import { $t } from '#/locales';
import { useAuthStore } from '#/store';

const authStore = useAuthStore();
const userStore = useUserStore();
const directoryManaged = ref(false);
const loaded = ref(false);
onMounted(async () => {
  const profile = await getCurrentUserProfileApi();
  directoryManaged.value = Boolean(profile.identitySourceId && profile.identitySourceId !== '0');
  loaded.value = true;
});

const formSchema = computed((): VbenFormSchema[] => {
  return [
    {
      fieldName: 'oldPassword',
      label: $t('core.profile.oldPassword'),
      component: 'VbenInputPassword',
      componentProps: {
        placeholder: $t('core.profile.oldPasswordPlaceholder'),
      },
    },
    {
      fieldName: 'newPassword',
      label: $t('core.profile.newPassword'),
      component: 'VbenInputPassword',
      componentProps: {
        passwordStrength: true,
        placeholder: $t('core.profile.newPasswordPlaceholder'),
      },
    },
    {
      fieldName: 'confirmPassword',
      label: $t('core.profile.confirmPassword'),
      component: 'VbenInputPassword',
      componentProps: {
        passwordStrength: true,
        placeholder: $t('core.profile.confirmPasswordPlaceholder'),
      },
      dependencies: {
        async resolve({ values }) {
          const rules = await (() => {
            const { newPassword } = values;
            return z
              .string({ error: $t('core.profile.confirmPasswordPlaceholder') })
              .min(1, { message: $t('core.profile.confirmPasswordPlaceholder') })
              .refine((value) => value === newPassword, {
                message: $t('core.profile.passwordMismatch'),
              });
          })();
          return { rules };
        },
        triggerFields: ['newPassword'],
      },
    },
  ];
});

async function handleSubmit(values: Recordable<any>) {
  await changeCurrentUserPasswordApi({
    newPassword: values.newPassword,
    oldPassword: values.oldPassword,
  });
  if (userStore.userInfo) {
    userStore.setUserInfo({
      ...userStore.userInfo,
      mustChangePassword: false,
      passwordExpired: false,
    });
  }
  message.success($t('core.profile.passwordChanged'));
  await authStore.logout(false);
}
</script>
<template>
  <a-alert v-if="directoryManaged" type="info" :message="$t('identity.managedPassword')" />
  <a-alert
    v-if="!directoryManaged && userStore.userInfo?.passwordExpired"
    class="mb-4 w-1/3"
    show-icon
    type="warning"
    :message="$t('core.profile.passwordExpiredNotice')"
  />
  <ProfilePasswordSetting
    v-else-if="loaded"
    class="w-1/3"
    :form-schema="formSchema"
    @submit="handleSubmit"
  />
</template>
