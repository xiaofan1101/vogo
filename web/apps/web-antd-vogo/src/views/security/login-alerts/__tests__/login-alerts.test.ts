import type { Slots } from 'vue';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import LoginAlerts from '../index.vue';

const api = vi.hoisted(() => ({
  codes: new Set<string>(),
  hidden: new Set<string>(),
  list: vi.fn(),
}));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { userId: '10' } }) }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((key) => api.codes.has(key)),
  }),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/system/login-log', () => ({ getLoginAlertsApi: api.list }));
vi.mock('#/components/history-range-picker.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.extra?.(), slots.search?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/account-security/index.vue', () => ({
  default: {
    props: ['member', 'open', 'record'],
    setup(props: { member: boolean; open: boolean; record?: { id: string } }) {
      return () =>
        props.open ? h('aside', [props.member ? 'member' : 'admin', props.record?.id]) : null;
    },
  },
}));
const fieldsReady = ref(true);
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({
    ready: fieldsReady,
    canView: (field: string, resource: string) =>
      field !== 'alertReason' || !api.hidden.has(resource),
  }),
}));

const cleanup: (() => void)[] = [];
async function flush() {
  await nextTick();
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}
async function mountPage(...codes: string[]) {
  api.codes = new Set(codes);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(LoginAlerts);
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}
function page(username: string) {
  return {
    accountCount: 1,
    totalCapped: false,
    deviceCount: 0,
    locationCount: 0,
    bothCount: 6,
    total: 6,
    items: [
      {
        id: '123',
        accountId: '9007199254741001',
        username,
        alertReason: 'both',
        ip: '203.0.113.5',
        loginTime: '2026-12-12 12:00:00',
      },
    ],
  };
}
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  api.list.mockReset();
  api.hidden.clear();
  fieldsReady.value = true;
});

describe('login alerts', () => {
  it('never requests alerts when neither scope is available', async () => {
    const host = await mountPage();
    expect(host.textContent).toContain('monitor-dashboard.noPermission');
    expect(api.list).not.toHaveBeenCalled();
  });
  it('waits for field access to resolve before selecting a scope', async () => {
    fieldsReady.value = false;
    api.list.mockResolvedValue(page('ready'));
    const host = await mountPage('security:admin-alert:list');
    expect(api.list).not.toHaveBeenCalled();
    expect(host.textContent).not.toContain('monitor-dashboard.noPermission');
    fieldsReady.value = true;
    await flush();
    expect(api.list).toHaveBeenCalledExactlyOnceWith('admin', expect.objectContaining({ page: 1 }));
  });
  it('skips scopes with a hidden reason before requesting a page', async () => {
    api.list.mockResolvedValue(page('permitted'));
    api.hidden.add('security:login-log');
    await mountPage('security:admin-alert:list', 'security:member-alert:list');
    expect(api.list).toHaveBeenCalledExactlyOnceWith(
      'member',
      expect.objectContaining({ page: 1 }),
    );
  });
  it('does not request a hidden reason even with the menu grant', async () => {
    api.hidden.add('security:login-log');
    const host = await mountPage('security:admin-alert:list');
    expect(api.list).not.toHaveBeenCalled();
    expect(host.textContent).toContain('monitor-dashboard.noPermission');
  });
  it('uses only the allowed member scope and requires separate account access', async () => {
    api.list.mockResolvedValue(page('member-only'));
    const host = await mountPage('security:member-alert:list', 'system:user:security');
    expect(api.list).toHaveBeenCalledExactlyOnceWith(
      'member',
      expect.objectContaining({ page: 1 }),
    );
    expect(host.textContent).not.toContain('security.center.admins');
    expect(host.querySelector('.ant-table-row')?.textContent).toContain('security.center.both');
    expect(host.querySelector('.table-row-actions')?.textContent).not.toContain('security.title');

    expect([...host.querySelectorAll('.tabular-nums')].map((node) => node.textContent)).toEqual([
      '1',
      '0',
      '0',
      '6',
    ]);
  });
  it('clears filters and ignores late responses when switching accounts', async () => {
    const late = Promise.withResolvers<ReturnType<typeof page>>();
    api.list.mockReturnValueOnce(late.promise).mockResolvedValueOnce(page('member-name'));
    const host = await mountPage(
      'security:admin-alert:list',
      'security:member-alert:list',
      'member:tenant-member:security',
    );
    const draft = host.querySelector<HTMLInputElement>('input.ant-input')!;
    draft.value = 'old';
    draft.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    host.querySelectorAll<HTMLInputElement>('input[type="radio"]')[1]!.click();
    await flush();
    late.resolve(page('late-admin'));
    await flush();
    expect(api.list).toHaveBeenLastCalledWith(
      'member',
      expect.objectContaining({ username: undefined, page: 1 }),
    );
    expect(draft.value).toBe('');
    expect(host.textContent).toContain('member-name');
    expect(host.textContent).not.toContain('late-admin');
    host.querySelector<HTMLButtonElement>('button[title="security.title"]')!.click();
    await flush();
    expect(host.querySelector('aside')?.textContent).toBe('member9007199254741001');
  });
});
