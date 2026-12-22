import { computed } from 'vue';

import { useAntdDesignTokens } from '@vben/hooks';
import { i18n, localeDirection } from '@vben/locales';
import { preferences, usePreferences } from '@vben/preferences';

import { createGlobalState } from '@vueuse/core';
import { ConfigProvider, message, notification, theme } from 'ant-design-vue';

// antd 4.2.6 的局部 ConfigProvider 默认用 ltr 并回写静态提示的方向，嵌套时也要传入。
export const antdDirection = computed(() => localeDirection(i18n.global.locale.value));

// 路由安装前和根组件共用同一份 token，只监听一次偏好和界面配色。
export const useAntdTheme = createGlobalState(() => {
  const { isDark } = usePreferences();
  const { tokens } = useAntdDesignTokens();
  return computed(() => {
    const algorithm = [isDark.value ? theme.darkAlgorithm : theme.defaultAlgorithm];
    if (preferences.app.compact) algorithm.push(theme.compactAlgorithm);
    return { algorithm, token: tokens };
  });
});

export function syncStaticFeedback() {
  const direction = antdDirection.value;
  const config = { direction, theme: useAntdTheme().value };
  // 4.2.6 的 config 类型只声明了旧版颜色，运行时会把这两项原样传给静态实例的 ConfigProvider。
  ConfigProvider.config(config as Parameters<typeof ConfigProvider.config>[0]);

  // 首个通知在创建自己的 ConfigProvider 之前就按 rtl 选择容器，不能等它挂载后再设置。
  const rtl = direction === 'rtl';
  message.config({ rtl });
  notification.config({ rtl });
}
