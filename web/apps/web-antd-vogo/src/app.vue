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
    <App>
      <RouterView />
    </App>
  </ConfigProvider>
</template>

<style>
/* 静态通知挂在 body 下，用入口 HTML 的 .vogo-app 限定作用范围，覆盖根组件挂载前的首次通知。
   antd 4.2.6 按创建时的方向缓存容器。切回 LTR 时保留未读通知并让它跟随页面。 */
html[dir='ltr'] body:has(.vogo-app) .ant-notification-rtl {
  direction: ltr;
}

/* antd 4.2.6 的默认右浮动覆盖了 RTL 样式。按通知的实际方向对齐，切换语言时也适用于已打开的通知。 */
body:has(.vogo-app) .ant-notification-notice-btn {
  float: inline-end;
}
</style>
