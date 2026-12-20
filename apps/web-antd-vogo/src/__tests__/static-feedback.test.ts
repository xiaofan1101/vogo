import { createApp, nextTick } from 'vue';

import { setTemporaryThemeMode } from '@vben/preferences';

import { message, Modal, notification, theme } from 'ant-design-vue';
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest';

import App from '../app.vue';
import { setupI18n } from '../locales';

// happy-dom 不加载页面的主题变量，给 app.vue 提供固定的暗色浮层背景。
vi.mock('@vben/hooks', () => ({
  useAntdDesignTokens: () => ({ tokens: { colorBgElevated: '#1f1f1f' } }),
}));

describe('static feedback on the dark Arabic app', () => {
  const app = createApp(App);
  let pageHash: string;

  beforeAll(async () => {
    await setupI18n(app, { initialLocale: 'ar-EG' });
    setTemporaryThemeMode('dark');
    app.component('RouterView', {
      setup() {
        pageHash = theme.useToken().hashId.value;
        return () => null;
      },
    });
    app.mount(document.createElement('div'));
    await nextTick();

    message.success('تم الحفظ', 0);
    Modal.confirm({ title: 'هل تريد المتابعة؟' });
    notification.open({ duration: 0, message: 'تم الحفظ' });
    await nextTick();
  });

  afterAll(() => {
    message.destroy();
    Modal.destroyAll();
    notification.destroy();
    app.unmount();
  });

  // 文档自身的 dir 也会让文字右对齐。单独检查弹层有没有启用 antd 的 RTL 样式。
  it.each([
    ['message.success', '.ant-message-success.ant-message-rtl'],
    ['Modal.confirm', '.ant-modal-wrap-rtl .ant-modal-confirm, .ant-modal-confirm-rtl'],
    ['notification.open', '.ant-notification-rtl .ant-notification-notice'],
  ])('enables RTL styles for %s', (_, selector) => {
    expect(document.documentElement.dir).toBe('rtl');
    expect(document.querySelector(selector), selector).not.toBeNull();
  });

  // 比对页面上下文生成的主题类名，不依赖 antd 内部的哈希值或 happy-dom 的样式计算。
  it.each(['.ant-message-notice', '.ant-modal-confirm', '.ant-notification-notice'])(
    'uses the page theme for %s',
    (selector) => {
      expect(pageHash).toBeTruthy();
      expect(document.querySelector(selector)?.classList).toContain(pageHash);
    },
  );
});
