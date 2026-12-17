import { createApp, h } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, expect, it, vi } from 'vitest';

import TableRowMore from '../table-row-more.vue';

vi.mock('@vben/access', () => ({
  useAccess: () => ({ hasAccessByCodes: ([code]: string[]) => code === 'edit' }),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
let dispose: () => void;
afterEach(() => {
  dispose?.();
  document.body.replaceChildren();
});
it('allows distinct actions with the same permission and an unrestricted action', async () => {
  const run = vi.fn();
  const items = [
    { key: 'preview', label: '预览', run },
    { key: 'rename', label: '改名', access: 'edit', run: vi.fn() },
    { key: 'move', label: '移动', access: 'edit', run: vi.fn() },
    { key: 'delete', label: '删除', access: 'delete', run: vi.fn() },
  ];
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(TableRowMore, { items }) });
  app.use(Antd);
  app.mount(host);
  dispose = () => app.unmount();
  host.querySelector('button')!.click();
  const entries = () => [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')];
  await vi.waitFor(() =>
    expect(entries().map((node) => node.textContent?.trim())).toEqual(['预览', '改名', '移动']),
  );
  entries()[0]!.click();
  expect(run).toHaveBeenCalledOnce();
});
