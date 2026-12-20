import type { RenderFunction } from 'vue';

import { createApp, h, nextTick, resolveComponent } from 'vue';

import { changeLocale } from '@vben/locales';
import { setTemporaryThemeMode, updatePreferences } from '@vben/preferences';

import { Input, message, Modal, notification, theme } from 'ant-design-vue';
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest';

import { registerAntdComponents } from '../adapter/antd-components';
import { syncStaticFeedback } from '../adapter/antd-config';
import App from '../app.vue';
import FormDrawer from '../components/form-drawer.vue';
import { setupI18n } from '../locales';

// happy-dom 不加载页面 CSS 变量。保留一个自定义主色，浮层背景由实际的深浅色算法生成。
vi.mock('@vben/hooks', () => ({
  useAntdDesignTokens: () => ({ tokens: { colorPrimary: '#006be6' } }),
}));

vi.mock('../api/request', () => ({ requestClient: {} }));
vi.mock('../composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => false, canView: () => true }),
}));

const surfaces = ['.ant-message-notice', '.ant-modal-confirm', '.ant-notification-notice'];

async function createArabicApp(render: RenderFunction = () => null) {
  const app = createApp(App);
  await setupI18n(app, { initialLocale: 'ar-EG' });
  setTemporaryThemeMode('dark');
  let page: ReturnType<typeof theme.useToken>;
  app.component('RouterView', {
    setup() {
      page = theme.useToken();
      return render;
    },
  });
  return { app, pageHash: () => page.hashId.value };
}

async function clearFeedback() {
  message.destroy();
  Modal.destroyAll();
  notification.destroy();
  await vi.waitFor(() => {
    expect(
      document.querySelector('.ant-modal-confirm, .ant-message, .ant-notification'),
    ).toBeNull();
  });
}

it('configures the first notification, route loading and request errors before mount', async () => {
  const { app, pageHash } = await createArabicApp();
  syncStaticFeedback();
  // 通知先于其他静态实例创建，避免它们的 ConfigProvider 帮忙同步方向。
  notification.open({ duration: 0, message: 'تم الحفظ' });
  message.loading('تحميل', 0);
  message.error('خطأ', 0);
  Modal.confirm({ title: 'هل تريد المتابعة؟' });
  await nextTick();
  const classes = surfaces.map((selector) => document.querySelector(selector)?.className);
  const missingRtl = [
    '.ant-notification-rtl',
    '.ant-message-loading.ant-message-rtl',
    '.ant-message-error.ant-message-rtl',
    '.ant-modal-wrap-rtl',
  ].filter((selector) => !document.querySelector(selector));
  app.mount(document.createElement('div'));
  try {
    expect(missingRtl).toEqual([]);
    for (const className of classes) expect(className).toContain(pageHash());
  } finally {
    app.unmount();
    await clearFeedback();
  }
});

describe('static feedback on the dark Arabic app', () => {
  let fixture: Awaited<ReturnType<typeof createArabicApp>>;

  beforeAll(async () => {
    fixture = await createArabicApp();
    fixture.app.mount(document.createElement('div'));
    await nextTick();

    message.success('تم الحفظ', 0);
    Modal.confirm({ title: 'هل تريد المتابعة؟' });
    notification.open({ duration: 0, message: 'تم الحفظ' });
    await nextTick();
  });

  afterAll(async () => {
    fixture.app.unmount();
    await clearFeedback();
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
  it.each(surfaces)('uses the page theme for %s', (selector) => {
    expect(fixture.pageHash()).toBeTruthy();
    expect(document.querySelector(selector)?.classList).toContain(fixture.pageHash());
  });
});

it('keeps the page theme and RTL for a drawer, a read-only field and the first notification', async () => {
  const { app, pageHash } = await createArabicApp(() =>
    h(FormDrawer, { open: true, title: 'Edit' }, () =>
      h(resolveComponent('AFormItem'), { name: 'name' }, () => h(Input)),
    ),
  );
  registerAntdComponents(app);
  const host = document.createElement('div');
  try {
    app.mount(host);
    await nextTick();
    const field = document.querySelector<HTMLInputElement>('.ant-drawer-rtl input');
    expect(field?.disabled).toBe(true);
    expect(field?.classList).toContain(pageHash());
    notification.open({ duration: 0, message: 'تم الحفظ' });
    await nextTick();
    expect(document.querySelector('.ant-notification')?.classList).toContain(
      'ant-notification-rtl',
    );
    expect(document.querySelector('.ant-notification-notice')?.classList).toContain(pageHash());
  } finally {
    app.unmount();
    await clearFeedback();
  }
});

it('updates static feedback when switching language, appearance and compact mode', async () => {
  const { app, pageHash } = await createArabicApp();
  app.mount(document.createElement('div'));
  try {
    let previous = pageHash();
    for (const [locale, mode, compact] of [
      ['en-US', 'light', false],
      ['en-US', 'light', true],
      ['ar-EG', 'dark', false],
    ] as const) {
      await changeLocale(locale);
      setTemporaryThemeMode(mode);
      updatePreferences({ app: { compact } });
      await nextTick();
      expect(pageHash()).not.toBe(previous);
      previous = pageHash();

      notification.open({ duration: 0, message: locale });
      message.success(locale, 0);
      Modal.confirm({ title: locale });
      await nextTick();
      const rtl = locale === 'ar-EG';
      for (const selector of ['.ant-message-success', '.ant-modal-wrap', '.ant-notification']) {
        expect(document.querySelector(selector)?.className.includes('-rtl'), selector).toBe(rtl);
      }
      for (const selector of surfaces) {
        expect(document.querySelector(selector)?.classList, selector).toContain(pageHash());
      }
      await clearFeedback();
    }
  } finally {
    app.unmount();
    await clearFeedback();
  }
});

it('preserves a persistent notification and updates its theme across a locale change', async () => {
  const { app, pageHash } = await createArabicApp();
  app.mount(document.createElement('div'));
  try {
    notification.warning({ duration: 0, message: 'Keep open' });
    await nextTick();
    const original = document.querySelector('.ant-notification-notice');
    const dark = pageHash();
    await changeLocale('en-US');
    setTemporaryThemeMode('light');
    await nextTick();
    expect(pageHash()).not.toBe(dark);
    expect(document.querySelector('.ant-notification-notice')).toBe(original);
    expect(original?.classList).toContain(pageHash());
    expect(original?.textContent).toContain('Keep open');
  } finally {
    app.unmount();
    await clearFeedback();
  }
});
