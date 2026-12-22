import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import PurgedTenants from '../purged-tenants.vue';

const api = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/tenant/tenant', () => ({ getPurgedTenantListApi: api.list }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountList(onReprovision = vi.fn()) {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(PurgedTenants, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        onReprovision,
        open: open.value,
      }),
  });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  open.value = true;
  await flush();
  return { onReprovision, open };
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('purged tenants', () => {
  it('lists purged tenants and hands the chosen one over for reactivation', async () => {
    const purged = { archivedAt: '2026-10-01T00:00:00Z', id: 't_old', name: 'Old tenant' };
    api.list.mockResolvedValue({ items: [purged], total: 1 });
    const { onReprovision, open } = await mountList();

    expect(api.list).toHaveBeenCalledWith({ keyword: undefined, page: 1, pageSize: 10 });
    const row = document.querySelector('.ant-modal .ant-table-tbody tr.ant-table-row')!;
    expect(row.textContent).toContain('t_old');
    [...row.querySelectorAll<HTMLButtonElement>('button')]
      .find((button) => button.textContent?.trim() === 'tenant.list.reprovision')!
      .click();
    await flush();

    expect(onReprovision).toHaveBeenCalledWith(purged);
    expect(open.value).toBe(false);
  });
});
