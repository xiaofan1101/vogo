import type { RoleApi } from '#/api/system/role';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import RoleEdit from '../edit.vue';

const mocks = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: { get: mocks.get, post: mocks.post } }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({ onBeforeRouteLeave: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => false }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('#/composables/use-field-access', () => ({
  refreshFieldAccess: vi.fn().mockResolvedValue(undefined),
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

const role: RoleApi.Item = {
  code: 'operator',
  createdAt: '',
  createdBy: '',
  createdByName: '',
  dataScope: 4,
  deptIds: [],
  fieldPermissions: [],
  id: '3',
  isBuiltin: false,
  name: '运营',
  remark: '',
  sort: 0,
  status: 1,
  updatedAt: '',
  updatedBy: '',
  updatedByName: '',
};

const preview = {
  account: 'alice',
  currentScope: 4,
  departmentTotal: 3,
  departments: [
    { id: '10', name: '研发部', reason: 'extra' },
    { id: '11', name: '前端组', reason: 'extra' },
    { id: '12', name: '市场部', reason: 'base' },
  ],
  deptId: '12',
  deptName: '市场部',
  proposedDeptTotal: 3,
  proposedScope: 2,
  selfIncluded: true,
  userId: '1',
};

const departments = [
  { assignable: true, hasChildren: true, id: '10', name: '研发部', pid: '0' },
  { assignable: true, hasChildren: false, id: '11', name: '前端组', pid: '10' },
  { assignable: true, hasChildren: false, id: '12', name: '市场部', pid: '0' },
];
// 角色授权的部门按上级分批取，或按编号回显。
function departmentPage(params: { ids?: string[]; pid?: string }) {
  const items = params.ids
    ? departments.filter((dept) => params.ids!.includes(dept.id))
    : departments.filter((dept) => dept.pid === (params.pid ?? '0'));
  return { items, total: items.length };
}

async function openDataTab(current: Partial<RoleApi.Item> = {}) {
  const workspace = {
    apis: [],
    canGrantAllData: true,
    catalogVersion: 'catalog-v1',
    fields: [],
    menuIds: [],
    menus: [],
    role: { ...role, ...current },
    version: 'role-v1',
  };
  mocks.get.mockImplementation(async (url: string, config?: { params: { ids?: string[] } }) =>
    url === '/admin/role/departments' ? departmentPage(config?.params ?? {}) : workspace,
  );
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(RoleEdit, { open: true, record: role }) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  [...document.querySelectorAll<HTMLButtonElement>('.workspace-tabs button')]
    .find((button) => button.textContent?.trim() === 'role-permissions.data')!
    .click();
  await vi.waitFor(() => expect(document.querySelector('.scope-options button')).not.toBeNull());
}

function clickScope(scope: number) {
  [...document.querySelectorAll<HTMLButtonElement>('.scope-options button')]
    .find((button) => button.textContent?.includes(`role-permissions.scopes.${scope}`))!
    .click();
}

function department(name: string) {
  return [...document.querySelectorAll<HTMLElement>('.department-row')].find((row) =>
    row.textContent?.includes(name),
  )!;
}

async function expandDepartment(name: string) {
  [...document.querySelectorAll<HTMLElement>('.department-tree .ant-tree-treenode')]
    .find((node) => node.textContent?.includes(name))!
    .querySelector<HTMLElement>('.ant-tree-switcher')!
    .click();
  await flush();
}

async function checkDepartment(name: string) {
  department(name).querySelector<HTMLInputElement>('.ant-checkbox-input')!.click();
  await flush();
}

function previewRequests() {
  return mocks.post.mock.calls.filter(([url]) => url === '/admin/role/scope-preview');
}

async function save() {
  [...document.querySelectorAll<HTMLButtonElement>('.workspace-footer button')]
    .find((button) => button.textContent?.trim() === 'role-permissions.save')!
    .click();
  await flush();
}

function savedRole() {
  return mocks.post.mock.calls.find(([url]) => url === '/admin/role/permissions/update')?.[1];
}

beforeEach(() => {
  mocks.post.mockImplementation(async (url: string) =>
    url === '/admin/role/scope-preview' ? preview : {},
  );
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('role data scope', () => {
  it('saves a base scope with extra departments and previews what the role can see', async () => {
    await openDataTab();
    expect(document.body.textContent).toContain('role-permissions.extraDepartmentsRule');

    clickScope(2);
    await flush();
    // 先只取顶层部门，展开时才取下级。
    expect(department('研发部')).toBeDefined();
    expect(department('前端组')).toBeUndefined();
    await expandDepartment('研发部');
    expect(mocks.get).toHaveBeenCalledWith('/admin/role/departments', {
      params: { page: 1, pageSize: 100, pid: '10' },
      paramsSerializer: 'brackets',
    });
    // 先勾子部门再勾上级：上级已包含子部门，只保存上级。
    await checkDepartment('前端组');
    await checkDepartment('研发部');
    expect(department('前端组').textContent).toContain('role-permissions.inheritedDepartment');
    expect(
      department('前端组').querySelector<HTMLInputElement>('.ant-checkbox-input')!.disabled,
    ).toBe(true);

    await vi.waitFor(() =>
      expect(previewRequests().at(-1)?.[1]).toEqual({
        dataScope: 2,
        deptIds: ['10'],
        includeOutside: false,
        userId: undefined,
      }),
    );
    await vi.waitFor(() =>
      expect(document.querySelector('.preview-result strong')?.textContent).toBe('3'),
    );
    expect(document.body.textContent).toContain('role-permissions.currentNotDraft');
    const rows = [...document.querySelectorAll('.scope-preview-rows > div')].map((row) =>
      row.textContent?.trim(),
    );
    expect(rows).toEqual([
      '研发部role-permissions.byExtra',
      '前端组role-permissions.byExtra',
      '市场部role-permissions.byBase',
    ]);

    await save();
    expect(savedRole()).toEqual(
      expect.objectContaining({ dataScope: 2, deptIds: ['10'], id: '3' }),
    );
  });

  it('keeps extra departments when granting all data', async () => {
    await openDataTab({ dataScope: 2, deptIds: ['12'] });

    clickScope(1);
    await flush();
    expect(document.body.textContent).toContain('role-permissions.allPreservesExtra');
    expect(
      department('研发部').querySelector<HTMLInputElement>('.ant-checkbox-input')!.disabled,
    ).toBe(true);

    await save();
    expect(savedRole()).toEqual(expect.objectContaining({ dataScope: 1, deptIds: ['12'] }));
  });
});
