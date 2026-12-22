import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import DeptTreeSelect from '../dept-tree-select.vue';

const api = vi.hoisted(() => ({ codes: ['system:dept:list'], list: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.includes(code)),
  }),
}));
vi.mock('@vben/preferences', () => ({ preferences: { app: { locale: 'zh-CN' } } }));
vi.mock('#/api/system/dept', () => ({ DEPT_PAGE_SIZE: 2, getDeptListApi: api.list }));

const depts = [
  { id: '1', name: '研发中心', pid: '0' },
  { id: '2', name: '市场部', pid: '0' },
  { id: '3', name: '财务部', pid: '0' },
  { id: '11', name: '前端组', pid: '1' },
];
// 每批 2 个；搜索平铺返回并带上级路径；按编号回显。
function serve(params: { ids?: string[]; keyword?: string; page?: number; pid?: string }) {
  const rows = depts.map((dept) => ({
    ...dept,
    hasChildren: depts.some((child) => child.pid === dept.id),
    identitySourceId: '0',
    status: 1,
  }));
  if (params.ids) return { items: rows.filter((row) => params.ids!.includes(row.id)), total: 0 };
  if (params.keyword) {
    const items = rows
      .filter((row) => row.name.includes(params.keyword!))
      .map((row) => ({ ...row, treePath: row.pid === '1' ? [{ id: '1', name: '研发中心' }] : [] }));
    return { items, total: items.length };
  }
  const level = rows.filter((row) => row.pid === (params.pid ?? '0'));
  const page = params.page ?? 1;
  return { items: level.slice((page - 1) * 2, page * 2), total: level.length };
}

const cleanup: (() => void)[] = [];
async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountSelect(props: Record<string, unknown> = {}, initial?: string | string[]) {
  api.list.mockImplementation(async (params: Parameters<typeof serve>[0]) => serve(params));
  const value = ref(initial);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({
    render: () =>
      h(DeptTreeSelect, {
        ...props,
        'onUpdate:value': (next: string | string[] | undefined) => (value.value = next),
        value: value.value,
      }),
  });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return { host, value };
}

async function openDropdown(host: HTMLElement) {
  host
    .querySelector<HTMLElement>('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
}

function treeNodes() {
  return [...document.querySelectorAll<HTMLElement>('.ant-select-tree-treenode')].filter((item) =>
    item.textContent?.trim(),
  );
}

function node(name: string) {
  return treeNodes().find((item) => item.textContent?.trim() === name);
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  api.codes = ['system:dept:list'];
});

describe('department tree select', () => {
  it('shows selected names by id without loading the tree', async () => {
    const { host } = await mountSelect({ multiple: true }, ['11', '2']);
    expect(api.list).toHaveBeenCalledTimes(1);
    expect(api.list).toHaveBeenCalledWith({ ids: ['11', '2'] });
    const selected = [...host.querySelectorAll('.ant-select-selection-item-content')].map((item) =>
      item.textContent?.trim(),
    );
    expect(selected).toEqual(['前端组', '市场部']);
  });

  it('loads a level at a time, pages a long level and searches on the server', async () => {
    const { host, value } = await mountSelect({ excludeId: '2' });
    await openDropdown(host);
    expect(api.list).toHaveBeenLastCalledWith({ page: 1, pageSize: 2 });
    expect(treeNodes().map((item) => item.textContent?.trim())).toEqual([
      '研发中心',
      '市场部',
      'common.more',
    ]);
    // 编辑部门时上级不能是自己：自己不能选，也不能展开。
    expect(node('市场部')!.classList.contains('ant-select-tree-treenode-disabled')).toBe(true);

    node('common.more')!.querySelector('button')!.click();
    await flush();
    expect(api.list).toHaveBeenLastCalledWith({ page: 2, pageSize: 2 });
    expect(node('财务部')).toBeDefined();

    node('研发中心')!.querySelector<HTMLElement>('.ant-select-tree-switcher')!.click();
    await flush();
    expect(api.list).toHaveBeenLastCalledWith({ page: 1, pageSize: 2, pid: '1' });
    node('前端组')!.querySelector<HTMLElement>('.ant-select-tree-node-content-wrapper')!.click();
    await flush();
    expect(value.value).toBe('11');

    await openDropdown(host);
    const input = host.querySelector<HTMLInputElement>('input')!;
    input.value = '前端';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await vi.waitFor(() =>
      expect(api.list).toHaveBeenLastCalledWith({ keyword: '前端', page: 1, pageSize: 2 }),
    );
    await flush();
    expect(node('研发中心 / 前端组')).toBeDefined();
  });

  it('does not request departments without permission to list them', async () => {
    api.codes = [];
    const { host } = await mountSelect({ missingLabel: '范围外' }, '11');
    await openDropdown(host);
    expect(api.list).not.toHaveBeenCalled();
    expect(host.querySelector('.ant-select-selection-item')?.textContent?.trim()).toBe('范围外');
  });
});
