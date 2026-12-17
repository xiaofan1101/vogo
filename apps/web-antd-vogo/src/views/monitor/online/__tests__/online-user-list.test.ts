import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import OnlineUserPage from '../index.vue';

const api = vi.hoisted(() => ({ canKick: true, kick: vi.fn(), list: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => api.canKick }) }));
vi.mock('#/api/monitor/online', () => ({
  getOnlineListApi: api.list,
  kickOnlineUserApi: api.kick,
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.batch?.(), slots.default?.()]);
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
  vi.clearAllMocks();
  api.canKick = true;
});

const sessions = [
  { ip: '10.0.0.8', loginTime: '2026-12-09 09:00:00', userId: '9', username: 'alice' },
  { ip: '10.0.0.9', loginTime: '2026-12-09 09:30:00', userId: '9', username: 'alice' },
  { ip: '10.0.0.7', loginTime: '2026-12-09 10:00:00', userId: '12', username: 'bob' },
];

async function mountPage() {
  api.list.mockResolvedValue({ items: sessions, total: sessions.length });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(OnlineUserPage) });
  app.use(Antd);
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
