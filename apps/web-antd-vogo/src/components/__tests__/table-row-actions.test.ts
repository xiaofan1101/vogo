import { createApp } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, expect, it, vi } from 'vitest';

import TableRowActions from '../table-row-actions.vue';

vi.mock('@vben/access', () => ({
  useAccess: () => ({ hasAccessByCodes: ([code]: string[]) => code === 'edit' }),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
let dispose: () => void;
afterEach(() => {
  dispose?.();
  document.body.replaceChildren();
});
function mountActions(items: InstanceType<typeof TableRowActions>['$props']['items']) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(TableRowActions, { items });
  app.use(Antd);
  app.mount(host);
  dispose = () => app.unmount();
  return host;
}

it('allows distinct actions with the same permission and an unrestricted action', async () => {
  const run = vi.fn();
  const items = [
    { key: 'view', label: '详情', run: vi.fn() },
    { key: 'update', label: '编辑', run: vi.fn() },
    { key: 'preview', label: '预览', run },
    { key: 'rename', label: '改名', access: 'edit', run: vi.fn() },
    { key: 'move', label: '移动', access: 'edit', run: vi.fn() },
    { key: 'delete', label: '删除', access: 'delete', run: vi.fn() },
  ];
  const host = mountActions(items);
  expect([...host.querySelectorAll('button')].map((b) => b.textContent?.trim())).toEqual([
    '详情',
    '编辑',
    'common.more',
  ]);
  host.querySelector<HTMLButtonElement>('[aria-haspopup=menu]')!.click();
  const entries = () => [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')];
  await vi.waitFor(() =>
    expect(entries().map((node) => node.textContent?.trim())).toEqual(['预览', '改名', '移动']),
  );
  entries()[0]!.click();
  expect(run).toHaveBeenCalledOnce();
});

it('filters before collapsing and blocks a second click while a request is pending', async () => {
  let resolve!: () => void;
  const promise = new Promise<void>((done) => {
    resolve = done;
  });
  const run = vi.fn(() => promise);
  const items = [
    { key: 'remove', label: '停用', danger: true, run: vi.fn() },
    { key: 'none', label: '隐藏', visible: false, run: vi.fn() },
    { key: 'denied', label: '禁止', access: 'delete', run: vi.fn() },
    { key: 'edit', label: '编辑', run },
    { key: 'preview', label: '预览', disabled: true, title: '等待完成', run: vi.fn() },
  ];
  const host = mountActions(items);
  const buttons = [...host.querySelectorAll('button')];
  expect(buttons.map((b) => b.textContent?.trim())).toEqual(['编辑', '预览', '停用']);
  expect(buttons[1]?.disabled).toBe(true);
  buttons[0]!.click();
  buttons[0]!.click();
  expect(run).toHaveBeenCalledOnce();
  resolve();
  await vi.waitFor(() => expect(buttons[0]?.disabled).toBe(false));
});
