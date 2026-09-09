<script lang="ts" setup>
import type { VbenFormSchema } from '@vben/common-ui';
import type { Recordable } from '@vben/types';

import { computed, onMounted, ref, watchEffect } from 'vue';

import { AuthenticationLogin, z } from '@vben/common-ui';
import { $t } from '@vben/locales';

import { getTenantPublicConfigApi } from '#/api/core/tenant';
import {
  authorizeIdentityApi,
  getIdentityProvidersApi,
  type IdentityProvider,
} from '#/api/system/identity-source';
import { useAuthStore } from '#/store';

defineOptions({ name: 'Login' });

const authStore = useAuthStore();
const providers = ref<IdentityProvider[]>([]);
const providerId = ref('local');
const redirecting = ref(false);
async function enterpriseRedirect() {
  if (redirecting.value) return;
  redirecting.value = true;
  try {
    const result = await authorizeIdentityApi(providerId.value);
    window.location.assign(result.url);
  } finally {
    redirecting.value = false;
  }
}
onMounted(async () => {
  try {
    providers.value = await getIdentityProvidersApi();
  } catch {
    providers.value = [];
  }
});

const BUILT_IN_SYSTEM_NAME = 'Vogo SaaS \u5e73\u53f0';
const detectedTenantId = ref('default');
const rememberAccountEnabled = ref(true);
const systemName = ref('');

const localizedSystemName = computed(() =>
  systemName.value === BUILT_IN_SYSTEM_NAME ? $t('core.login.defaultSystemName') : systemName.value,
);

watchEffect(() => {
  if (localizedSystemName.value) {
    document.title = localizedSystemName.value;
  }
});

const formSchema = computed<VbenFormSchema[]>(() => {
  const schema: VbenFormSchema[] = [
    {
      component: 'VbenInput',
      componentProps: {
        placeholder: $t('core.login.accountPlaceholder'),
      },
      fieldName: 'username',
      label: $t('core.login.account'),
      rules: z.string().min(1, { message: $t('authentication.usernameTip') }),
    },
    {
      component: 'VbenInputPassword',
      componentProps: {
        placeholder: $t('core.login.passwordPlaceholder'),
      },
      fieldName: 'password',
      label: $t('core.login.password'),
      rules: z.string().min(1, { message: $t('authentication.passwordTip') }),
    },
  ];
  return schema;
});

function handleLogin(values: Recordable<any>) {
  if (providerId.value !== 'local')
    return authStore.authIdentityLogin({
      id: providerId.value,
      username: values.username,
      password: values.password,
    });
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
  <!-- A single root inherits the authentication layout's width and transition attributes. -->
  <div>
    <div v-if="providers.length" class="mb-6">
      <a-select
        v-model:value="providerId"
        style="width: 100%"
        :aria-label="$t('identity.loginMethod')"
        :options="[
          { value: 'local', label: $t('identity.localLogin') },
          ...providers.map((p) => ({ value: p.id, label: p.name })),
        ]"
      />
    </div>
    <template
      v-if="providerId !== 'local' && providers.find((p) => p.id === providerId)?.kind !== 'ldap'"
    >
      <h2 class="mb-6 text-xl font-semibold">{{ $t('identity.enterpriseLogin') }}</h2>
      <a-button
        type="primary"
        size="large"
        block
        :loading="redirecting"
        @click="enterpriseRedirect"
      >
        {{ $t('identity.continueLogin') }}
      </a-button>
    </template>
    <AuthenticationLogin
      v-else
      :form-schema="formSchema"
      :loading="authStore.loginLoading"
      :show-code-login="false"
      :show-forget-password="false"
      :show-qrcode-login="false"
      :show-register="false"
      :show-remember-me="rememberAccountEnabled"
      :show-third-party-login="false"
      :title="localizedSystemName"
      @submit="handleLogin"
    />
  </div>
</template>
