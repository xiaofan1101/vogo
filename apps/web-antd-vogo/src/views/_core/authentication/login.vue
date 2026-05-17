<script lang="ts" setup>
import type { VbenFormSchema } from "@vben/common-ui";
import type { BasicOption } from "@vben/types";

import { computed, markRaw, onMounted, ref } from "vue";

import { AuthenticationLogin, SliderCaptcha, z } from "@vben/common-ui";
import { $t } from "@vben/locales";

import { getTenantPublicConfigApi } from "#/api/core/tenant";
import { useAuthStore } from "#/store";

defineOptions({ name: "Login" });

const authStore = useAuthStore();
const detectedTenantId = ref("default");

const MOCK_USER_OPTIONS: BasicOption[] = [
  {
    label: "Super",
    value: "vben",
  },
  {
    label: "Admin",
    value: "admin",
  },
  {
    label: "User",
    value: "jack",
  },
];

const formSchema = computed((): VbenFormSchema[] => {
  return [
    {
      component: "VbenInput",
      componentProps: {
        placeholder: detectedTenantId.value,
      },
      fieldName: "tenantId",
      label: "租户ID",
      rules: z.string().optional().default(detectedTenantId.value),
    },
    {
      component: "VbenSelect",
      componentProps: {
        options: MOCK_USER_OPTIONS,
        placeholder: $t("authentication.selectAccount"),
      },
      fieldName: "selectAccount",
      label: $t("authentication.selectAccount"),
      rules: z
        .string()
        .min(1, { message: $t("authentication.selectAccount") })
        .optional()
        .default("vben"),
    },
    {
      component: "VbenInput",
      componentProps: {
        placeholder: $t("authentication.usernameTip"),
      },
      dependencies: {
        trigger(values, form) {
          if (values.selectAccount) {
            const findUser = MOCK_USER_OPTIONS.find((item) => item.value === values.selectAccount);
            if (findUser) {
              form.setValues({
                password: "123456",
                username: findUser.value,
              });
            }
          }
        },
        triggerFields: ["selectAccount"],
      },
      fieldName: "username",
      label: $t("authentication.username"),
      rules: z.string().min(1, { message: $t("authentication.usernameTip") }),
    },
    {
      component: "VbenInputPassword",
      componentProps: {
        placeholder: $t("authentication.password"),
      },
      fieldName: "password",
      label: $t("authentication.password"),
      rules: z.string().min(1, { message: $t("authentication.passwordTip") }),
    },
    {
      component: markRaw(SliderCaptcha),
      fieldName: "captcha",
      rules: z.boolean().refine((value) => value, {
        message: $t("authentication.verifyRequiredTip"),
      }),
    },
  ];
});

onMounted(async () => {
  try {
    const config = await getTenantPublicConfigApi({ host: window.location.host });
    detectedTenantId.value = config.tenantId || "default";
    if (config.systemName) {
      document.title = config.systemName;
    }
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
    @submit="authStore.authLogin"
  />
</template>
