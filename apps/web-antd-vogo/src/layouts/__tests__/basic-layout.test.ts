import type { PropType } from 'vue';

import type { NotificationItem } from '@vben/layouts';

import { createApp, nextTick } from 'vue';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import BasicLayout from '../basic.vue';

const state = vi.hoisted(() => ({
  inbox: vi.fn(),
  logout: vi.fn(),
  markRead: vi.fn(),
  push: vi.fn(),
  subscribe: vi.fn(),
}));

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: state.push }) }));
vi.mock('@vben/hooks', () => ({
  useWatermark: () => ({ destroyWatermark: vi.fn(), updateWatermark: vi.fn() }),
}));
vi.mock('@vben/preferences', () => ({
  preferences: {
    app: { defaultAvatar: '', watermark: false, watermarkContent: '' },
    widget: { lockScreen: false },
  },
}));
vi.mock('@vben/stores', async () => {
  const { reactive } = await import('vue');
  const access = reactive({
    browserSession: 'token',
    isLockScreen: false,
    lockScreen: () => {},
    loginExpired: false,
  });
  return {
    useAccessStore: () => access,
    useUserStore: () => ({ userInfo: { realName: 'Alice', username: 'alice' } }),
  };
});
vi.mock('@vben/layouts', async () => {
  const { defineComponent: define, h: render } = await import('vue');
  const emitter = (testId: string, event: string) =>
    define({
      emits: [event],
      setup:
        (_, { emit }) =>
        () =>
          render('button', { 'data-test': testId, onClick: () => emit(event), type: 'button' }),
    });
  return {
    // 顶栏布局：渲染页面传入的插槽，按钮模拟顶栏发出的退出登录事件。
    BasicLayout: define({
      emits: ['clearPreferencesAndLogout', 'logout'],
      setup:
        (_, { emit, slots }) =>
        () =>
          render('div', [
            render('button', {
              'data-test': 'layout-logout',
              onClick: () => emit('logout'),
              type: 'button',
            }),
            render('button', {
              'data-test': 'layout-clear-logout',
              onClick: () => emit('clearPreferencesAndLogout'),
              type: 'button',
            }),
            slots['user-dropdown']?.(),
            slots.notification?.(),
          ]),
    }),
    LockScreen: define({ render: () => null }),
    // 顶栏通知面板：逐条显示标题，点击时把这条通知交回页面。
    Notification: define({
      props: { notifications: { default: () => [], type: Array as PropType<NotificationItem[]> } },
      emits: ['onClick'],
      setup:
        (props, { emit }) =>
        () =>
          render(
            'ul',
            { 'data-test': 'notifications' },
            props.notifications.map((item) =>
              render('li', [
                render(
                  'button',
                  { onClick: () => emit('onClick', item), type: 'button' },
                  item.title,
                ),
              ]),
            ),
          ),
    }),
    UserDropdown: emitter('dropdown-logout', 'logout'),
  };
});
vi.mock('@vben/common-ui', () => ({
  AuthenticationLoginExpiredModal: () => null,
}));
vi.mock('#/views/_core/authentication/login.vue', () => ({
  default: () => null,
}));
vi.mock('#/api/core/auth', () => ({ unlockScreenApi: vi.fn() }));
vi.mock('#/api/core/lock-screen', () => ({
  getLockScreenPreferencesApi: vi.fn(async () => ({ autoLock: { minutes: 0 } })),
}));
vi.mock('#/api/notification-center/notice', () => ({
  clearInboxApi: vi.fn(),
  dismissInboxItemApi: vi.fn(),
  getInboxApi: state.inbox,
  markAllInboxReadApi: vi.fn(),
  markInboxReadApi: state.markRead,
  subscribeInboxApi: state.subscribe,
}));
vi.mock('#/store', () => ({ useAuthStore: () => ({ logout: state.logout }) }));
vi.mock('../avatar-refresh', () => ({ useAvatarRefresh: vi.fn() }));
vi.mock('../encryption-notice.vue', () => ({
  default: () => null,
}));
vi.mock('../maintenance-notice.vue', () => ({
  default: () => null,
}));
vi.mock('../lock-screen-background', () => ({ useLockScreenBackground: () => undefined }));
vi.mock('../auto-lock', async () => {
  const { ref } = await import('vue');
  return { autoLockMinutes: ref(0), useAutoLock: vi.fn() };
});

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountLayout() {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(BasicLayout);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}

function inboxPage(items: { id: string; isRead: boolean; title: string }[], unreadCount: number) {
  return {
    items: items.map((item) => ({ content: '', createdAt: '2026-12-01 10:00:00', ...item })),
    total: items.length,
    unreadCount,
  };
}

function titles(host: HTMLElement) {
  return [...host.querySelectorAll('[data-test="notifications"] button')].map((button) =>
    button.textContent?.trim(),
  );
}

beforeEach(() => {
  state.subscribe.mockImplementation(() => new Promise(() => {}));
  state.inbox.mockResolvedValue(
    inboxPage([{ id: '11', isRead: false, title: 'Maintenance tonight' }], 3),
  );
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('basic layout inbox', () => {
  it('uses the real inbox instead of demo notifications', async () => {
    const host = await mountLayout();

    expect(state.inbox).toHaveBeenCalledWith({ page: 1, pageSize: 20 });
    expect(titles(host)).toEqual(['Maintenance tonight']);
    const bell = host.querySelector('[aria-label^="core.inbox.unreadCount"]')!;
    expect(bell.getAttribute('aria-label')).toBe('core.inbox.unreadCount:{"count":3}');
    expect(bell.querySelector(':scope > span')?.textContent).toBe('3');
  });

  it('reloads the header inbox when the server pushes a change', async () => {
    const host = await mountLayout();
    expect(state.subscribe).toHaveBeenCalledTimes(1);
    state.inbox.mockResolvedValue(
      inboxPage(
        [
          { id: '12', isRead: false, title: 'Invoice issued' },
          { id: '11', isRead: false, title: 'Maintenance tonight' },
        ],
        4,
      ),
    );

    const onMessage = state.subscribe.mock.calls[0]![0] as () => Promise<void>;
    await onMessage();
    await flush();

    expect(titles(host)).toEqual(['Invoice issued', 'Maintenance tonight']);
  });

  it('handles a cancelled background refresh after a push without publishing it', async () => {
    const host = await mountLayout();
    const onMessage = state.subscribe.mock.calls[0]![0] as () => Promise<void>;
    state.inbox.mockRejectedValueOnce(new DOMException('', 'AbortError'));
    await onMessage();
    await flush();
    expect(titles(host)).toEqual(['Maintenance tonight']);
  });

  it('marks a clicked notification read and opens it in the inbox', async () => {
    state.markRead.mockResolvedValue({});
    const host = await mountLayout();

    host.querySelector<HTMLButtonElement>('[data-test="notifications"] button')!.click();
    await flush();

    expect(state.markRead).toHaveBeenCalledWith('11');
    expect(state.push).toHaveBeenCalledWith({ name: 'Inbox', query: { id: '11' } });
  });
});

describe('basic layout logout', () => {
  it.each(['layout-logout', 'layout-clear-logout', 'dropdown-logout'])(
    'handles the %s event emitted by the header layout',
    async (testId) => {
      const host = await mountLayout();

      host.querySelector<HTMLButtonElement>(`[data-test="${testId}"]`)!.click();
      await flush();

      expect(state.logout).toHaveBeenCalledWith(false);
    },
  );
});
