<script lang="ts" setup>
import type { VbenFormSchema } from "@vben/common-ui";
import type { Recordable } from "@vben/types";

import { computed, markRaw, onMounted, ref } from "vue";

import { AuthenticationLogin, SliderCaptcha, z } from "@vben/common-ui";
import { $t } from "@vben/locales";

import { getTenantPublicConfigApi } from "#/api/core/tenant";
import { useAuthStore } from "#/store";

defineOptions({ name: "Login" });

const authStore = useAuthStore();
const detectedTenantId = ref("default");
const loginCaptchaEnabled = ref(true);
const rememberAccountEnabled = ref(true);
const systemName = ref("");

const formSchema = computed<VbenFormSchema[]>(() => {
  const schema: VbenFormSchema[] = [
    {
      component: "VbenInput",
      componentProps: {
        placeholder: "请输入管理员账号",
      },
      fieldName: "username",
      label: "管理员账号",
      rules: z.string().min(1, { message: $t("authentication.usernameTip") }),
    },
    {
      component: "VbenInputPassword",
      componentProps: {
        placeholder: "请输入登录密码",
      },
      fieldName: "password",
      label: "登录密码",
      rules: z.string().min(1, { message: $t("authentication.passwordTip") }),
    },
  ];
  if (loginCaptchaEnabled.value) {
    schema.push({
      component: markRaw(SliderCaptcha),
      fieldName: "captcha",
      label: "滑块验证",
      rules: z.boolean().refine((value) => value, {
        message: $t("authentication.verifyRequiredTip"),
      }),
    });
  }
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
    detectedTenantId.value = config.tenantId || "default";
    if (config.systemName) {
      systemName.value = config.systemName;
      document.title = config.systemName;
    }
    loginCaptchaEnabled.value = config.loginCaptchaEnabled !== false;
    rememberAccountEnabled.value = config.rememberAccountEnabled !== false;
    if (config.theme?.primaryColor) {
      document.documentElement.style.setProperty("--vben-primary", config.theme.primaryColor);
    }
  } catch {
    detectedTenantId.value = "default";
  }
});
</script>

<template>
  <AuthenticationLogin
    :form-schema="formSchema"
    :loading="authStore.loginLoading"
    :show-remember-me="rememberAccountEnabled"
    :title="systemName"
    @submit="handleLogin"
  />
</template>
