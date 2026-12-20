<script lang="ts" setup>
import { watchEffect } from 'vue';

import { App, ConfigProvider } from 'ant-design-vue';

import { antdDirection, syncStaticFeedback, useAntdTheme } from '#/adapter/antd-config';
import { antdLocale } from '#/locales';

defineOptions({ name: 'App' });

const tokenTheme = useAntdTheme();
watchEffect(syncStaticFeedback);
</script>

<template>
  <ConfigProvider :direction="antdDirection" :locale="antdLocale" :theme="tokenTheme">
    <App root-class-name="vogo-app">
      <RouterView />
    </App>
  </ConfigProvider>
</template>

<style>
/* 静态通知挂在 body 下，antd 4.2.6 按创建时的方向缓存容器。切回 LTR 时保留未读通知并让它跟随页面。 */
html[dir='ltr'] body:has(.vogo-app) .ant-notification-rtl {
  direction: ltr;
}
</style>
