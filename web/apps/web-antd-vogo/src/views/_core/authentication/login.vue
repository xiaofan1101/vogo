<script lang="ts" setup>
import type { VbenFormSchema } from '@vben/common-ui';
import type { Recordable } from '@vben/types';

import type { IdentityProvider } from '#/api/system/identity-source';

import { computed, markRaw, onMounted, ref, watchEffect } from 'vue';

import { AuthenticationLogin, z } from '@vben/common-ui';
import { $t } from '@vben/locales';

import { getTenantPublicConfigApi } from '#/api/core/tenant';
import { authorizeIdentityApi, getIdentityProvidersApi } from '#/api/system/identity-source';
import { applyTenantBrand } from '#/composables/use-tenant-brand';
import { useAuthStore } from '#/store';

import ImageCaptchaInput from './image-captcha-input.vue';
import { useLoginCaptcha } from './login-captcha';
import LoginMfaStep from './login-mfa-step.vue';

defineOptions({ name: 'Login' });

interface LoginFormExpose {
  getFormApi: () => { setFieldValue: (field: string, value: unknown) => unknown };
}

const authStore = useAuthStore();
const captcha = useLoginCaptcha();
const loginForm = ref<LoginFormExpose>();
/** 本地或企业认证通过且账号开启了二次验证时的票据；有票据时显示第二步。 */
const mfaTicket = ref('');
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

let tenantRequest: Promise<string> | undefined;
const rememberAccountEnabled = ref(true);
const systemName = ref('');

watchEffect(() => {
  if (systemName.value) {
    document.title = systemName.value;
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
  // 服务端要求验证码（同一 IP 失败较多）后才显示，点击图片换一张。
  if (captcha.required.value) {
    schema.push({
      component: markRaw(ImageCaptchaInput),
      componentProps: {
        image: captcha.image.value,
        loading: captcha.loading.value,
        onRefresh: () => captcha.refresh(),
        placeholder: $t('core.login.captchaPlaceholder'),
        refreshLabel: $t('core.login.captchaRefresh'),
      },
      fieldName: 'captchaAnswer',
      label: $t('core.login.captcha'),
      rules: z.string().min(1, { message: $t('core.login.captchaRequired') }),
    });
  }
  return schema;
});

/**
 * 按访问域名识别租户，登录要等它的结果：还没返回就提交、或者租户停用而查询失败时，不能当成平台租户去登录。
 * 失败原因由请求层提示，下次提交重新查询。
 */
function resolveTenantId() {
  tenantRequest ??= loadTenantConfig().catch((error) => {
    tenantRequest = undefined;
    throw error;
  });
  return tenantRequest;
}

async function loadTenantConfig() {
  const config = await getTenantPublicConfigApi({ host: window.location.host });
  if (config.systemName) {
    systemName.value = config.systemName;
  }
  rememberAccountEnabled.value = config.rememberAccountEnabled !== false;
  applyTenantBrand(config);
  // 租户要求每次后台登录都填图形验证码（系统配置 → 安全策略 → 后台登录图形验证码）。
  if (config.loginCaptchaRequired) {
    await captcha.requireUpfront();
  }
  return config.tenantId || 'default';
}

async function handleLogin(values: Recordable<unknown>) {
  const local = providerId.value === 'local';
  let tenantId = '';
  try {
    if (local) tenantId = await resolveTenantId();
  } catch {
    return;
  }
  try {
    const result = local
      ? await authStore.authLogin({
          ...values,
          ...captcha.captchaParams(values.captchaAnswer),
          tenantId,
        })
      : await authStore.authIdentityLogin({
          id: providerId.value,
          username: String(values.username ?? ''),
          password: String(values.password ?? ''),
        });
    mfaTicket.value = result.mfaTicket ?? '';
  } catch (error) {
    if (!local) return;
    // 错误提示由请求层显示；验证码用过即作废，失败后换一张并清空输入。
    await captcha.handleLoginFailure(error);
    loginForm.value?.getFormApi().setFieldValue('captchaAnswer', '');
  }
}

function backToPassword() {
  mfaTicket.value = '';
  // 第一步提交过的验证码已经作废，重新输入密码时换一张。
  if (captcha.required.value) {
    void captcha.refresh();
  }
}

onMounted(() => {
  void resolveTenantId().catch(() => {});
});
</script>

<template>
  <!-- A single root inherits the authentication layout's width and transition attributes. -->
  <div>
    <div v-if="providers.length && !mfaTicket" class="mb-6">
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
    <LoginMfaStep
      v-if="mfaTicket"
      :ticket="mfaTicket"
      @back="backToPassword"
      @success="mfaTicket = ''"
    />
    <template
      v-else-if="
        providerId !== 'local' && providers.find((p) => p.id === providerId)?.kind !== 'ldap'
      "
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
      ref="loginForm"
      :form-schema="formSchema"
      :loading="authStore.loginLoading"
      :show-code-login="false"
      :show-forget-password="providerId === 'local'"
      :show-qrcode-login="false"
      :show-register="false"
      :show-remember-me="rememberAccountEnabled"
      :show-third-party-login="false"
      :title="systemName"
      @submit="handleLogin"
    />
  </div>
</template>
