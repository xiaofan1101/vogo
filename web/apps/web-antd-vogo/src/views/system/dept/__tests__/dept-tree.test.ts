import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import DeptManagement from '../index.vue';

const mocks = vi.hoisted(() => ({ deptIds: [] as unknown[], get: vi.fn(), post: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get, post: mocks.post } }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({ hasAccessByCodes: () => true }),
}));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['openDeleted', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.batch?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/dict-select.vue', () => ({ default: { render: () => null } }));
// 员工列表在 deptId 变化时重新请求，这里记下它先后收到的部门。
vi.mock('../employees.vue', () => ({
  default: {
    props: ['deptId'],
    setup(props: { deptId?: string }) {
      return () => {
        mocks.deptIds.push(props.deptId);
        return null;
      };
    },
  },
}));
vi.mock('../edit.vue', () => ({ default: { render: () => null } }));

interface Dept {
  id: string;
  name: string;
  pid: string;
  treePath?: { id: string; name: string }[];
}
const depts: Dept[] = [
  { id: '1', name: '研发中心', pid: '0' },
  { id: '2', name: '市场部', pid: '0' },
  { id: '3', name: '财务部', pid: '0' },
  { id: '11', name: '前端组', pid: '1' },
];
const PAGE = 2;

// 按接口的分批规则返回：搜索平铺并带上级路径，否则按上级分页（这里每页 2 个，便于测「更多」）。
function serve(params: { keyword?: string; page: number; pid?: string }) {
  const rows = depts.map((dept) => ({
    ...dept,
    canReorder: true,
    hasChildren: depts.some((child) => child.pid === dept.id),
    identitySourceId: '0',
    leaderUserId: '0',
    leaderUserName: '',
    status: 1,
  }));
  if (params.keyword) {
    const items = rows
      .filter((row) => row.name.includes(params.keyword!))
      .map((row) => ({ ...row, treePath: row.pid === '1' ? [{ id: '1', name: '研发中心' }] : [] }));
    return { items, total: items.length };
  }
  const level = rows.filter((row) => row.pid === (params.pid ?? '0'));
  return { items: level.slice((params.page - 1) * PAGE, params.page * PAGE), total: level.length };
}

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPage() {
  mocks.get.mockImplementation(
    async (_url: string, config: { params: Parameters<typeof serve>[0] }) => {
      // 像真实请求一样隔一拍才返回：树控件和页面会在这期间同时要同一个部门的下级。
      await new Promise((resolve) => setTimeout(resolve, 0));
      return serve(config.params);
    },
  );
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(DeptManagement) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function nodeNames() {
  return [...document.querySelectorAll('.organization-tree .ant-tree-treenode')]
    .map((node) => node.querySelector('.organization-node .truncate')?.textContent?.trim())
    .filter(Boolean);
}

async function clickButton(text: string) {
  [...document.querySelectorAll<HTMLButtonElement>('.ant-form button')]
    .find((button) => button.textContent?.trim() === text)!
    .click();
  await flush();
}

function deptRequests() {
  return mocks.get.mock.calls.map(([, config]) => config.params);
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  mocks.deptIds.length = 0;
});

describe('department tree', () => {
  it('loads departments level by level and pages a long level', async () => {
    await mountPage();
    // 只取顶层第一批；顶层不多时展开有下级的顶层部门，与原来默认看到第二层一致。
    expect(deptRequests()).toEqual([
      { page: 1, pageSize: 100, pid: '0' },
      { page: 1, pageSize: 100, pid: '1' },
    ]);
    expect(nodeNames()).toContain('前端组');
    expect(nodeNames()).not.toContain('财务部');

    [...document.querySelectorAll<HTMLButtonElement>('.organization-tree button')]
      .find((button) => button.textContent?.trim() === 'common.more')!
      .click();
    await flush();
    expect(deptRequests().at(-1)).toEqual({ page: 2, pageSize: 100, pid: '0' });
    expect(nodeNames()).toContain('财务部');
    // 每次请求都限定了上级，不会读出租户的全部部门。
    expect(deptRequests().every((params) => params.pid)).toBe(true);
  });

  it('searches on the server and shows matches with their parents', async () => {
    await mountPage();
    const input = document.querySelector<HTMLInputElement>('.ant-form input')!;
    input.value = '前端';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    await clickButton('common.search');
    expect(deptRequests().at(-1)).toEqual({ keyword: '前端', page: 1, pageSize: 100 });
    expect(nodeNames()).toEqual([
      'identity.organization.all',
      '前端组 研发中心',
      'identity.employees.unassigned',
    ]);
    expect(document.querySelector('.organization-node-path')?.textContent).toBe('研发中心');
  });

  it('keeps expanded departments open after a refresh', async () => {
    await mountPage();
    expect(nodeNames()).toContain('前端组');
    await clickButton('common.refresh');
    expect(nodeNames()).toContain('前端组');
  });

  // 刷新时部门树会先清空再取：右侧员工列表这期间不能变成「全部组织」，否则多查一次全部员工。
  it('keeps the employee list on the selected department while refreshing', async () => {
    await mountPage();
    [...document.querySelectorAll<HTMLElement>('.organization-tree .ant-tree-node-content-wrapper')]
      .find((node) => node.textContent?.includes('前端组'))!
      .click();
    await flush();
    expect(mocks.deptIds.at(-1)).toBe('11');
    mocks.deptIds.length = 0;
    await clickButton('common.refresh');
    expect(new Set([...mocks.deptIds, '11'])).toEqual(new Set(['11']));
  });

  it('restores the expanded departments when a search is reset', async () => {
    await mountPage();
    const input = document.querySelector<HTMLInputElement>('.ant-form input')!;
    input.value = '市场';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    await clickButton('common.search');
    expect(nodeNames()).not.toContain('前端组');
    await clickButton('common.reset');
    expect(nodeNames()).toContain('前端组');
  });
});
