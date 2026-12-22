import type { DirectiveBinding, Slots } from 'vue';

import { computed, createApp, h, nextTick, reactive } from 'vue';

import { formatDateTime } from '@vben/utils';

import Antd, { Modal } from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterAll, afterEach, describe, expect, it, vi } from 'vitest';

import UserManagement from '../index.vue';

const mocks = vi.hoisted(() => ({ codes: [] as string[], get: vi.fn(), post: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get, post: mocks.post } }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? [key, ...Object.values(params)].join(' ') : key,
}));
vi.mock('vue-router', () => ({
  useRoute: () => reactive({ name: 'UserManagement', query: {} }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => mocks.codes.includes(code)),
  }),
}));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { roles: [], userId: '1' } }) }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true, ready: computed(() => true) }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['openDeleted', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [slots.search?.(), slots.batch?.(), slots.actions?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('../edit.vue', () => ({ default: { render: () => null } }));
vi.mock('../detail.vue', () => ({ default: { render: () => null } }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

// 与 v-access:code 的真实行为一致：没有权限码时移除元素。
function removeWithoutCode(element: HTMLElement, binding: DirectiveBinding<string>) {
  if (binding.arg === 'code' && !mocks.codes.includes(binding.value)) element.remove();
}

// 后端按 UTC 的 RFC 3339 返回锁定截止时间。
const LOCKED_UNTIL = '2026-12-10T02:00:00Z';
const RFC3339_WITH_OFFSET = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:Z|[+-]\d{2}:\d{2})$/;

const locked = {
  deptId: '0',
  id: '5',
  passwordChangeRequested: true,
  isLocked: true,
  lockedUntil: LOCKED_UNTIL,
  roleIds: [],
  status: 1,
  username: 'alice',
};
const active = {
  ...locked,
  passwordChangeRequested: false,
  id: '6',
  isLocked: false,
  lockedUntil: undefined,
  username: 'bob',
};

async function mountUsers(
  extra: {
    id: string;
    username: string;
    identitySourceId?: string;
    isPlatformSuperAdmin?: boolean;
  }[] = [],
) {
  const items = [locked, active, ...extra.map((row) => ({ ...active, ...row }))];
  mocks.get.mockResolvedValue({ items, searchableFields: [], total: items.length });
  mocks.post.mockResolvedValue({});
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(UserManagement) });
  app.use(Antd);
  app.directive('access', { mounted: removeWithoutCode });
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function rowOf(username: string) {
  return [...document.querySelectorAll<HTMLElement>('.ant-table-tbody tr.ant-table-row')].find(
    (row) => row.textContent?.includes(username),
  )!;
}

function cellOf(username: string, title: string) {
  const header = [...document.querySelectorAll('.ant-table-thead th')].map((cell) =>
    cell.textContent?.trim(),
  );
  return rowOf(username).children[header.indexOf(title)] as HTMLElement;
}

function buttonsOf(username: string) {
  return [...rowOf(username).querySelectorAll<HTMLButtonElement>('button')].map((button) =>
    button.textContent?.trim(),
  );
}

function clickRowButton(username: string, label: string) {
  [...rowOf(username).querySelectorAll<HTMLButtonElement>('button')]
    .find((button) => button.textContent?.trim() === label)!
    .click();
}

async function openLockDialog(username: string) {
  clickRowButton(username, 'system.texts.lock');
  await flush();
  const dialog = [...document.querySelectorAll<HTMLElement>('.ant-modal')].find((modal) =>
    modal.textContent?.includes(`system.texts.lockAccountArg0 ${username}`),
  )!;
  expect(dialog).toBeDefined();
  return dialog;
}

function listRequests() {
  return mocks.get.mock.calls.filter(([url]) => url === '/admin/user/list').length;
}

/**
 * 锁定弹窗关闭后，ant-design-vue 的退出动画还要再走几帧（requestAnimationFrame / setTimeout）。最后一条用例结束后
 * 测试环境立刻拆掉 window，机器忙时这几帧落在拆掉之后，报未处理的「window is not defined」。等这么久再拆。
 */
const MODAL_MOTION_SETTLE_MS = 1000;

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
  vi.useRealTimers();
  mocks.codes = [];
});

afterAll(async () => {
  await new Promise((resolve) => setTimeout(resolve, MODAL_MOTION_SETTLE_MS));
});

describe('administrator password change requests', () => {
  it('requires separate authorization from resetting a password', async () => {
    mocks.codes = ['system:user:resetPwd'];
    await mountUsers();
    expect(buttonsOf('bob')).toContain('system.texts.resetPassword');
    expect(document.body.textContent).not.toContain('system.user.passwordChange');
  });

  it.each([
    ['bob', '6', 'require'],
    ['alice', '5', 'cancel'],
  ])('confirms the correct request for %s', async (username, id, action) => {
    mocks.codes = ['system:user:forcePasswordChange'];
    const modal = vi.spyOn(Modal, 'confirm').mockReturnValue({ destroy: vi.fn(), update: vi.fn() });
    await mountUsers();
    clickRowButton(username, `system.user.passwordChange.${action}`);
    expect(mocks.post).not.toHaveBeenCalled();
    const config = modal.mock.calls[0]![0];
    expect(config.title).toContain(username);
    expect(config.content).toBe(`system.user.passwordChange.${action}Hint`);
    await config.onOk?.();
    expect(mocks.post).toHaveBeenCalledWith('/admin/user/password-change-request', {
      action,
      ids: [id],
    });
    expect(listRequests()).toBe(2);
  });

  it('blocks self, external accounts and protected administrators, including mixed selections', async () => {
    mocks.codes = ['system:user:forcePasswordChange'];
    await mountUsers([
      { id: '1', username: 'self' },
      { id: '7', username: 'external', identitySourceId: '2' },
      { id: '8', username: 'admin-user', isPlatformSuperAdmin: true },
    ]);
    for (const name of ['self', 'external', 'admin-user']) {
      const button = [...rowOf(name).querySelectorAll('button')].find(
        (b) => b.textContent?.trim() === 'system.user.passwordChange.require',
      );
      expect(button?.disabled).toBe(true);
    }
    const batch = () =>
      [...document.querySelectorAll('button')].find(
        (b) => b.textContent?.trim() === 'system.user.passwordChange.batch',
      )!;
    const toggle = async (name: string) => {
      rowOf(name).querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
      await flush();
    };
    expect(batch().disabled).toBe(true);
    await toggle('bob');
    expect(document.body.textContent).toContain('operations.common.selectedCount 1');
    expect(batch().disabled).toBe(false);
    await toggle('external');
    expect(batch().title).toBe('identity.managedPassword');
    expect(batch().disabled).toBe(true);
    await toggle('external');
    await toggle('alice');
    batch().click();
    await flush();
    document.querySelector<HTMLButtonElement>('.ant-popover .ant-btn-primary')!.click();
    await flush();
    expect(mocks.post).toHaveBeenCalledWith('/admin/user/password-change-request', {
      action: 'require',
      ids: ['6', '5'],
    });
    expect(batch().disabled).toBe(true);
  });
});

describe('user account lock', () => {
  it.each([
    ['system:user:lock', 'system.texts.lock'],
    ['system:user:resetPwd', 'system.texts.resetPassword'],
  ] as const)(
    'lets a slow %s finish after switching users without closing the new form',
    async (code, label) => {
      mocks.codes = [code];
      await mountUsers([{ id: '7', username: 'charlie' }]);
      const request = Promise.withResolvers<unknown>();
      mocks.post.mockReturnValueOnce(request.promise);
      clickRowButton('bob', label);
      await flush();
      const modal = document.querySelector<HTMLElement>('.ant-modal')!;
      const fillPassword = async () => {
        if (code !== 'system:user:resetPwd') return;
        const input = modal.querySelector<HTMLInputElement>('input[type="password"]')!;
        expect(input.value).toBe('');
        input.value = 'fake-input';
        input.dispatchEvent(new Event('input', { bubbles: true }));
        await flush();
      };
      await fillPassword();
      const submit = modal.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!;
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      submit.click();
      submit.click();
      await vi.advanceTimersByTimeAsync(2999);
      expect(mocks.post).toHaveBeenCalledTimes(1);
      expect(modal.querySelector('.ant-modal-close')).toBeNull();
      expect(modal.querySelector<HTMLButtonElement>('.ant-modal-footer button')!.disabled).toBe(
        true,
      );
      await vi.advanceTimersByTimeAsync(1);
      vi.useRealTimers();
      const collapse = modal.querySelector<HTMLButtonElement>('.ant-modal-footer button')!;
      expect(collapse.textContent).toBe('common.collapse');
      const waitForClose = () =>
        vi.waitFor(() => {
          const wrapper = modal.closest<HTMLElement>('.ant-modal-wrap');
          expect(!wrapper?.isConnected || wrapper.style.display === 'none').toBe(true);
        });
      collapse.click();
      await waitForClose();
      clickRowButton('charlie', label);
      await flush();
      await fillPassword();
      request.resolve({});
      await flush();
      expect(modal.textContent).toContain('charlie');
      expect(modal.closest<HTMLElement>('.ant-modal-wrap')?.style.display).not.toBe('none');
      expect(modal.querySelector<HTMLButtonElement>('.ant-modal-footer button')!.disabled).toBe(
        false,
      );
      expect(mocks.post).toHaveBeenCalledTimes(1);
      submit.click();
      await waitForClose();
      expect(mocks.post).toHaveBeenCalledTimes(2);
    },
  );

  it('shows until when an account is locked and unlocks it after confirmation', async () => {
    mocks.codes = ['system:user:unlock'];
    vi.spyOn(Modal, 'confirm').mockImplementation((config) => {
      void config.onOk?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
    await mountUsers();

    expect(cellOf('alice', 'system.texts.accountLock').textContent).toContain(
      'system.texts.locked',
    );
    expect(cellOf('alice', 'system.texts.lockUntil').textContent).toContain(
      formatDateTime(LOCKED_UNTIL),
    );
    expect(cellOf('bob', 'system.texts.accountLock').textContent?.trim()).toBe('—');
    // 只有解锁权限：锁定中的账号可以解锁，未锁定的账号没有锁定按钮。
    expect(buttonsOf('bob')).not.toContain('system.texts.lock');
    expect(buttonsOf('alice')).not.toContain('system.texts.lock');

    const before = listRequests();
    clickRowButton('alice', 'system.texts.unlock');
    await flush();

    expect(mocks.post).toHaveBeenCalledWith('/admin/user/unlock', { id: '5' });
    expect(listRequests()).toBe(before + 1);
  });

  it('locks an account until the chosen future time', async () => {
    mocks.codes = ['system:user:lock'];
    await mountUsers();
    // 只有锁定权限：锁定中的账号没有解锁按钮。
    expect(buttonsOf('alice')).not.toContain('system.texts.unlock');
    expect(buttonsOf('alice')).not.toContain('system.texts.lock');

    const dialog = await openLockDialog('bob');
    dialog.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();

    // 后端把不带时区的时间按服务器时区解释，浏览器与服务器时区不同时会差几个小时。
    expect(mocks.post).toHaveBeenCalledWith('/admin/user/lock', {
      id: '6',
      lockedUntil: expect.stringMatching(RFC3339_WITH_OFFSET),
    });
    const [, body] = mocks.post.mock.calls.find(([url]) => url === '/admin/user/lock')!;
    expect(dayjs(body.lockedUntil).isAfter(dayjs())).toBe(true);
  });

  it('locks an account until the picked time with its time zone offset', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 11, 9, 10, 15, 30));
    mocks.codes = ['system:user:lock'];
    await mountUsers();
    const dialog = await openLockDialog('bob');
    const input = dialog.querySelector<HTMLInputElement>('.ant-picker input')!;

    input.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    document
      .querySelector<HTMLElement>('.ant-picker-cell[title="2026-12-20"] .ant-picker-cell-inner')!
      .click();
    await flush();
    document.querySelector<HTMLButtonElement>('.ant-picker-ok button')!.click();
    await flush();
    const shown = input.value;
    dialog.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();

    expect(shown.startsWith('2026-12-20 ')).toBe(true);
    const [, body] = mocks.post.mock.calls.find(([url]) => url === '/admin/user/lock')!;
    expect(body.lockedUntil).toMatch(RFC3339_WITH_OFFSET);
    expect(dayjs(body.lockedUntil).format('YYYY-MM-DD HH:mm:ss')).toBe(shown);
  });
});
