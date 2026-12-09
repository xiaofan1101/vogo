import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/monitor/online', () => ({
  getOnlineListApi: api.list,
  kickOnlineUserApi: vi.fn(),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.default?.()]);
    },
  },
}));

import OnlineUserPage from '../index.vue';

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
});

describe('online user list', () => {
  it('lists every session returned in the backend list result', async () => {
    api.list.mockResolvedValue({
      items: [
        { ip: '10.0.0.8', loginTime: '2026-12-09 09:00:00', userId: '9', username: 'alice' },
        { ip: '10.0.0.9', loginTime: '2026-12-09 09:30:00', userId: '9', username: 'alice' },
      ],
      total: 2,
    });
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

    const rows = [...host.querySelectorAll('.ant-table-tbody .ant-table-row')].map(
      (row) => row.textContent ?? '',
    );
    expect(rows).toHaveLength(2);
    expect(rows[0]).toContain('10.0.0.8');
    expect(rows[1]).toContain('10.0.0.9');
  });
});
