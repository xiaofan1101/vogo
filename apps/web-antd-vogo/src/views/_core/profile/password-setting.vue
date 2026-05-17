<script setup lang="ts">
import type { Recordable } from "@vben/types";

import type { VbenFormSchema } from "#/adapter/form";

import { computed } from "vue";

import { ProfilePasswordSetting, z } from "@vben/common-ui";
import { useUserStore } from "@vben/stores";

import { message } from "ant-design-vue";

import { changeCurrentUserPasswordApi } from "#/api/system/user";
import { useAuthStore } from "#/store";

const authStore = useAuthStore();
const userStore = useUserStore();

const formSchema = computed((): VbenFormSchema[] => {
  return [
    {
      fieldName: "oldPassword",
      label: "旧密码",
      component: "VbenInputPassword",
      componentProps: {
        placeholder: "请输入旧密码",
      },
    },
    {
      fieldName: "newPassword",
      label: "新密码",
      component: "VbenInputPassword",
      componentProps: {
        passwordStrength: true,
        placeholder: "请输入新密码",
      },
    },
    {
      fieldName: "confirmPassword",
      label: "确认密码",
      component: "VbenInputPassword",
      componentProps: {
        passwordStrength: true,
        placeholder: "请再次输入新密码",
      },
      dependencies: {
        rules(values) {
          const { newPassword } = values;
          return z
            .string({ required_error: "请再次输入新密码" })
            .min(1, { message: "请再次输入新密码" })
            .refine((value) => value === newPassword, {
              message: "两次输入的密码不一致",
            });
        },
        triggerFields: ["newPassword"],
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
    });
  }
  message.success("密码修改成功，请重新登录");
  await authStore.logout(false);
}
</script>
<template>
  <ProfilePasswordSetting class="w-1/3" :form-schema="formSchema" @submit="handleSubmit" />
</template>
