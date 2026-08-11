<script lang="ts" setup>
import type { VbenFormSchema } from '@vben/common-ui';
import type { Recordable } from '@vben/types';

import { computed, onMounted, ref } from 'vue';

import { AuthenticationLogin, z } from '@vben/common-ui';
import { $t } from '@vben/locales';

import { getTenantPublicConfigApi } from '#/api/core/tenant';
import { useAuthStore } from '#/store';

defineOptions({ name: 'Login' });

const authStore = useAuthStore();
const detectedTenantId = ref('default');
const rememberAccountEnabled = ref(true);
const systemName = ref('');

const formSchema = computed<VbenFormSchema[]>(() => {
  const schema: VbenFormSchema[] = [
    {
      component: 'VbenInput',
      componentProps: {
        placeholder: '请输入管理员账号',
      },
      fieldName: 'username',
      label: '管理员账号',
      rules: z.string().min(1, { message: $t('authentication.usernameTip') }),
    },
    {
      component: 'VbenInputPassword',
      componentProps: {
        placeholder: '请输入登录密码',
      },
      fieldName: 'password',
      label: '登录密码',
      rules: z.string().min(1, { message: $t('authentication.passwordTip') }),
    },
  ];
  return schema;
});

function handleLogin(values: Recordable<any>) {
  return authStore.authLogin({
    ...values,
    tenantId: detectedTenantId.value,
  });
}

onMounted(async () => {
  try {
    const config = await getTenantPublicConfigApi({ host: window.location.host });
    detectedTenantId.value = config.tenantId || 'default';
    if (config.systemName) {
      systemName.value = config.systemName;
      document.title = config.systemName;
    }
    rememberAccountEnabled.value = config.rememberAccountEnabled !== false;
    if (config.theme?.primaryColor) {
      document.documentElement.style.setProperty('--vben-primary', config.theme.primaryColor);
    }
  } catch {
    detectedTenantId.value = 'default';
  }
});
</script>

<template>
  <AuthenticationLogin
    :form-schema="formSchema"
    :loading="authStore.loginLoading"
    :show-code-login="false"
    :show-forget-password="false"
    :show-qrcode-login="false"
    :show-register="false"
    :show-remember-me="rememberAccountEnabled"
    :show-third-party-login="false"
    :title="systemName"
    @submit="handleLogin"
  />
</template>
