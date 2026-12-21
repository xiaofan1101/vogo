import type { Slots } from 'vue';

import type { OnlineApi } from '#/api/monitor/online';

import { createApp, h, nextTick } from 'vue';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { registerAntdComponents } from '#/adapter/antd-components';

import OnlineUserPage from '../index.vue';

const api = vi.hoisted(() => ({ canKick: true, hideName: false, kick: vi.fn(), list: vi.fn() }));
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ browserSession: 'test' }) }));
vi.mock('#/api/core/field-access', () => ({
  getFieldAccessApi: async () => ({
    modes: { 'system:user': api.hideName ? { realName: 'hidden' } : {} },
    routes: {},
  }),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, values: Record<string, number>) => {
    if (key === 'monitor.online.summary')
      return `${values.accounts} accounts, ${values.sessions} sessions`;
    if (key === 'monitor.server.uptimeHours') return `${values.value}h`;
    if (key === 'monitor.server.uptimeMinutes') return `${values.value}m`;
    return key;
  },
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => api.canKick }) }));
vi.mock('#/api/monitor/online', () => ({
  getOnlineListApi: api.list,
  kickOnlineUserApi: api.kick,
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.titleExtra?.(), slots.batch?.(), slots.default?.()]);
    },
  },
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.useRealTimers();
  vi.clearAllMocks();
  api.canKick = true;
  api.hideName = false;
});

const alice: OnlineApi.Item = {
  ip: '10.0.0.8',
  loginTime: '2026-12-09T09:00:00Z',
  userId: '9',
  username: 'alice',
  realName: 'Alice Green',
  location: 'Internal',
  browser: 'Firefox',
  os: 'Windows',
};
const sessions = [
  alice,
  { ...alice, ip: '10.0.0.9', loginTime: '2026-12-09T09:30:00Z' },
  {
    ...alice,
    ip: '10.0.0.7',
    loginTime: '2026-12-09T10:00:00Z',
    userId: '12',
    username: 'bob',
    realName: 'Bob',
  },
];

async function mountPage(items = sessions) {
  api.list.mockResolvedValue({ items, total: items.length });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(OnlineUserPage) });
  registerAntdComponents(app);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}

function kickButton(host: ParentNode) {
  return [...host.querySelectorAll<HTMLButtonElement>('button')].find(
    (node) => node.textContent?.trim() === 'monitor.online.batchKick',
  );
}

describe('online user list', () => {
  it('separates accounts from sessions and shows the login environment and elapsed time', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-09T10:23:00Z'));
    const host = await mountPage();
    expect(host.textContent).toContain('2 accounts, 3 sessions');
    const row = host.querySelector('.ant-table-row')!;
    for (const text of ['Alice Green', 'Internal', 'Firefox', 'Windows', '1h23m']) {
      expect(row.textContent).toContain(text);
    }
  });

  it('does not show a hidden name in a cell or a tooltip', async () => {
    api.hideName = true;
    const host = await mountPage();
    expect(host.innerHTML).not.toContain('Alice Green');
    expect(host.textContent).toContain('Firefox');
    expect(host.textContent).not.toContain('system.texts.name');
  });

  it('keeps same-second logins from one IP independently selectable', async () => {
    const host = await mountPage([alice, { ...alice, browser: 'Chrome' }]);
    const checks = host.querySelectorAll<HTMLInputElement>('tbody .ant-checkbox-input');
    checks[0]!.click();
    await flush();
    expect([...checks].map((item) => item.checked)).toEqual([true, false]);
    expect(host.textContent).toContain('1 accounts, 2 sessions');
  });

  it('lists every session returned in the backend list result', async () => {
    const host = await mountPage();

    const rows = [...host.querySelectorAll('.ant-table-tbody .ant-table-row')].map(
      (row) => row.textContent ?? '',
    );
    expect(rows).toHaveLength(3);
    expect(rows[0]).toContain('10.0.0.8');
    expect(rows[1]).toContain('10.0.0.9');
  });

  it('signs out each selected account once after confirmation', async () => {
    api.kick.mockResolvedValue({});
    const host = await mountPage();
    expect(kickButton(host)?.disabled).toBe(true);

    host.querySelector<HTMLInputElement>('.ant-table-thead .ant-checkbox-input')!.click();
    await flush();
    kickButton(host)!.click();
    await flush();
    expect(api.kick).not.toHaveBeenCalled();
    await vi.waitFor(() =>
      expect(document.querySelector('.ant-popover .ant-btn-primary')).toBeTruthy(),
    );
    document.querySelector<HTMLButtonElement>('.ant-popover .ant-btn-primary')!.click();

    // 同一账号的两条会话只提交一次账号 ID。
    await vi.waitFor(() => expect(api.kick).toHaveBeenCalledExactlyOnceWith(['9', '12']));
    await flush();
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(kickButton(host)?.disabled).toBe(true);
  });

  it('hides selection without the kick permission', async () => {
    api.canKick = false;
    const host = await mountPage();
    expect(host.querySelector('.ant-table-thead .ant-checkbox-input')).toBeNull();
    expect(kickButton(host)).toBeUndefined();
  });
});
