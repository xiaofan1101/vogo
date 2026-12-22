import type { PropType } from 'vue';

import type { NotificationItem } from '@vben/layouts';

import { createApp, nextTick } from 'vue';

import { Modal } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import BasicLayout from '../basic.vue';

const state = vi.hoisted(() => ({
  clear: vi.fn(),
  dismiss: vi.fn(),
  inbox: vi.fn(),
  logout: vi.fn(),
  markAll: vi.fn(),
  markRead: vi.fn(),
  push: vi.fn(),
  replace: vi.fn(),
  route: undefined as unknown as { query: Record<string, string> },
  subscribe: vi.fn(),
}));

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('vue-router', async () => {
  const { reactive } = await import('vue');
  state.route = reactive({ query: {} });
  return {
    useRoute: () => state.route,
    useRouter: () => ({ push: state.push, replace: state.replace }),
  };
});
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
            slots.extra?.(),
          ]),
    }),
    LockScreen: define({ render: () => null }),
    // 顶栏通知面板：逐条显示标题，点击时把这条通知交回页面。
    Notification: define({
      props: { notifications: { default: () => [], type: Array as PropType<NotificationItem[]> } },
      emits: ['clear', 'makeAll', 'onClick', 'read', 'remove'],
      setup:
        (props, { emit }) =>
        () => [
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
          render('button', {
            'data-test': 'clear-notifications',
            onClick: () => emit('clear'),
            type: 'button',
          }),
          render('button', {
            'data-test': 'read-all',
            onClick: () => emit('makeAll'),
            type: 'button',
          }),
          ...(['read', 'remove'] as const).map((event) =>
            render('button', {
              'data-test': `${event}-first`,
              onClick: () => emit(event, props.notifications[0]!),
              type: 'button',
            }),
          ),
        ],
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
// 流程详情：打开时显示流程编号。
vi.mock('#/views/flow-center/components/instance-detail.vue', async () => {
  const { h: render } = await import('vue');
  return {
    // 异步组件按这个标记取 default。
    __esModule: true,
    default: {
      props: ['id', 'open'],
      setup: (props: { id: string; open: boolean }) => () =>
        props.open ? render('div', { 'data-test': 'flow-detail' }, props.id) : null,
    },
  };
});
vi.mock('#/api/core/auth', () => ({ unlockScreenApi: vi.fn() }));
vi.mock('#/api/core/lock-screen', () => ({
  getLockScreenPreferencesApi: vi.fn(async () => ({ autoLock: { minutes: 0 } })),
}));
vi.mock('#/api/notification-center/notice', () => ({
  clearInboxApi: state.clear,
  dismissInboxItemApi: state.dismiss,
  getInboxApi: state.inbox,
  markAllInboxReadApi: state.markAll,
  markInboxReadApi: state.markRead,
  notifyInboxChanged: () => window.dispatchEvent(new Event('vogo:inbox-changed')),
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

function inboxPage(
  items: { flowInstanceId?: string; id: string; isRead: boolean; title: string }[],
  unreadCount: number,
) {
  return {
    items: items.map((item) => ({
      content: '',
      createdAt: '2026-12-01 10:00:00',
      flowInstanceId: '',
      ...item,
    })),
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
  Modal.destroyAll();
  document.body.innerHTML = '';
  state.route.query = {};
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
    expect(host.querySelector('[data-test="flow-detail"]')).toBeNull();
  });

  it('opens the flow of a clicked flow notification in place', async () => {
    state.markRead.mockResolvedValue({});
    state.inbox.mockResolvedValue(
      inboxPage([{ flowInstanceId: '99', id: '11', isRead: false, title: 'New flow task' }], 1),
    );
    const host = await mountLayout();

    host.querySelector<HTMLButtonElement>('[data-test="notifications"] button')!.click();
    await flush();

    expect(state.markRead).toHaveBeenCalledWith('11');
    expect(host.querySelector('[data-test="flow-detail"]')?.textContent).toBe('99');
    expect(state.push).not.toHaveBeenCalled();
  });
});

describe('basic layout flow links', () => {
  it('opens the flow named in the address once and drops it from the address', async () => {
    state.route.query = { flow: '2135307372439015424', id: '11' };
    const host = await mountLayout();

    expect(host.querySelector('[data-test="flow-detail"]')?.textContent).toBe(
      '2135307372439015424',
    );
    expect(state.replace).toHaveBeenCalledExactlyOnceWith({ query: { id: '11' } });
  });

  it('ignores an address whose flow is not a number', async () => {
    state.route.query = { flow: '../../admin' };
    const host = await mountLayout();

    expect(host.querySelector('[data-test="flow-detail"]')).toBeNull();
    expect(state.replace).not.toHaveBeenCalled();
  });
});

describe('clearing the inbox from the header', () => {
  async function askToClear() {
    const host = await mountLayout();
    host.querySelector<HTMLButtonElement>('[data-test="clear-notifications"]')!.click();
    await flush();
    const dialog = document.querySelector<HTMLElement>('.ant-modal-confirm')!;
    expect(dialog.textContent).toContain('core.inbox.clearConfirm');
    expect(state.clear).not.toHaveBeenCalled();
    return { dialog, host };
  }

  it('asks first and clears only after confirmation', async () => {
    const { dialog, host } = await askToClear();
    state.inbox.mockResolvedValue(inboxPage([], 0));

    dialog.querySelector<HTMLButtonElement>('.ant-btn-primary')!.click();
    await flush();

    expect(state.clear).toHaveBeenCalledTimes(1);
    expect(titles(host)).toEqual([]);
  });

  it('keeps the messages when cancelled', async () => {
    const { dialog, host } = await askToClear();

    dialog.querySelector<HTMLButtonElement>('.ant-btn:not(.ant-btn-primary)')!.click();
    await flush();

    expect(state.clear).not.toHaveBeenCalled();
    expect(titles(host)).toEqual(['Maintenance tonight']);
  });
});

describe('telling the inbox page about header actions', () => {
  const changed = vi.fn();

  beforeEach(() => window.addEventListener('vogo:inbox-changed', changed));
  afterEach(() => window.removeEventListener('vogo:inbox-changed', changed));

  it.each([
    { action: 'read-first', call: state.markRead },
    { action: 'remove-first', call: state.dismiss },
    { action: 'read-all', call: state.markAll },
  ])('announces $action and reloads the header list once', async ({ action, call }) => {
    const host = await mountLayout();
    state.inbox.mockClear();

    host.querySelector<HTMLButtonElement>(`[data-test="${action}"]`)!.click();
    await flush();

    expect(call).toHaveBeenCalledTimes(1);
    expect(changed).toHaveBeenCalledTimes(1);
    expect(state.inbox).toHaveBeenCalledTimes(1);
  });

  it('announces a confirmed clear', async () => {
    const host = await mountLayout();
    host.querySelector<HTMLButtonElement>('[data-test="clear-notifications"]')!.click();
    await flush();
    document.querySelector<HTMLButtonElement>('.ant-modal-confirm .ant-btn-primary')!.click();
    await flush();
    expect(changed).toHaveBeenCalledTimes(1);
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
