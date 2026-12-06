import { watch } from 'vue';

import { preferences, updatePreferences } from '@vben/preferences';
import { setTimezoneHandler, useTimezoneStore } from '@vben/stores';

import { isSupportedTimezone, timezoneOptions } from '#/utils/timezone-options';

/** 偏好设置里的时区可用才返回：账号里存的值来自服务端，浏览器不认识的时区不能交给日期格式化。 */
function usableTimezone(value: unknown): string | undefined {
  return typeof value === 'string' && isSupportedTimezone(value) ? value : undefined;
}

/**
 * 让时区跟账号走：时区存在偏好设置的 app.timezone 里，这一项随偏好设置保存到账号（见 account-preferences.ts）。
 * 页头的时区弹窗和偏好设置抽屉改的都是它；登录后应用账号保存的时区，账号没选过时用本机时区（preferences.ts 的默认值）。
 * 选项是浏览器支持的全部时区，与系统设置里的时区下拉框同一份列表。返回停止同步的函数。
 */
export function setupAccountTimezone(): () => void {
  setTimezoneHandler({
    getTimezone: async () => usableTimezone(preferences.app.timezone),
    getTimezoneOptions: async () => timezoneOptions(),
    setTimezone: async (timezone) => updatePreferences({ app: { timezone } }),
  });
  const timezoneStore = useTimezoneStore();
  return watch(
    () => usableTimezone(preferences.app.timezone),
    (timezone) => {
      if (timezone && timezone !== timezoneStore.timezone) {
        void timezoneStore.setTimezone(timezone);
      }
    },
  );
}
