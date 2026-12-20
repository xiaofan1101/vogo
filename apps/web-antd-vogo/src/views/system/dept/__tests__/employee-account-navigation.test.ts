import type { Employee } from '#/api/system/employee';

import { createApp, h, nextTick, ref } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import { afterEach, describe, expect, it, vi } from 'vitest';

import { registerAntdComponents } from '#/adapter/antd-components';

import DirectoryEmployees from '../employees.vue';

const api = vi.hoisted(() => ({
  list: vi.fn(),
  primary: vi.fn(),
  associate: vi.fn(),
  departments: vi.fn(),
}));
const granted = ref<string[]>([]);
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ accessToken: '' }) }));
vi.mock('#/api/core/field-access', () => ({ getFieldAccessApi: vi.fn() }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => granted.value.includes(code)),
  }),
}));
vi.mock('#/api/system/dept', () => ({ getDeptListApi: api.departments }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/system/employee', () => ({
  getEmployeesApi: api.list,
  setEmployeePrimaryApi: api.primary,
  associateEmployeeApi: api.associate,
}));

const accountId = '9007199254740993';
const employee = (id: string, userId: string): Employee => ({
  id,
  userId,
  local: false,
  version: 1,
  primaryIdentityId: id,
  primaryDeptId: '0',
  primaryMode: 'pending',
  username: `employee-${id}`,
  displayName: `Employee ${id}`,
  sourceName: 'Directory',
  employmentStatus: 'active',
  departments: [],
});
const cleanups: (() => void)[] = [];
afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  granted.value = [];
  vi.clearAllMocks();
});

async function mountEmployees(
  items: Employee[],
  options: { canManage?: boolean; split?: boolean; unassigned?: boolean } = {},
) {
  api.list.mockResolvedValue({ items, total: items.length, canManage: options.canManage ?? false });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/system/dept', component: { render: () => null } },
      { path: '/system/user', name: 'UserManagement', component: { render: () => null } },
    ],
  });
  await router.push('/system/dept');
  const root = document.createElement('div');
  document.body.append(root);
  const deptId = ref(options.unassigned ? undefined : '42');
  const app = createApp(() =>
    h(DirectoryEmployees, {
      deptId: deptId.value,
      split: options.split,
      unassigned: options.unassigned,
    }),
  );
  registerAntdComponents(app);
  app.use(router).mount(root);
  cleanups.push(() => {
    app.unmount();
    root.remove();
  });
  await nextTick();
  await nextTick();
  return { deptId, root, router };
}

describe('employee account navigation', () => {
  it.each([true, false])(
    'requests the selected page size even for short member lists (split=%s)',
    async (split) => {
      granted.value = ['system:dept:members'];
      const { root, deptId } = await mountEmployees([employee('1', '0')], { split });
      expect(api.list).toHaveBeenCalledWith(expect.objectContaining({ page: 1, pageSize: 10 }));
      root
        .querySelector('.ant-pagination-options .ant-select-selector')!
        .dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }));
      await vi.waitFor(() => {
        const choices = [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')];
        expect(choices.map((option) => Number.parseInt(option.textContent))).toEqual([
          10, 20, 50, 100,
        ]);
      });
      document.querySelectorAll<HTMLElement>('.ant-select-item-option')[2]!.click();
      await vi.waitFor(() =>
        expect(api.list).toHaveBeenLastCalledWith(
          expect.objectContaining({ page: 1, pageSize: 50 }),
        ),
      );
      deptId.value = '77';
      await nextTick();
      expect(api.list).toHaveBeenLastCalledWith(
        expect.objectContaining({ deptId: '77', page: 1, pageSize: 50 }),
      );
    },
  );

  it('starts a new department at the first row and keeps the visible columns', async () => {
    granted.value = ['system:dept:members'];
    const { deptId, root } = await mountEmployees([employee('1', accountId)], { split: true });
    const body = root.querySelector<HTMLElement>('.ant-table-content')!;
    body.scrollTop = 340;
    body.scrollLeft = 180;
    api.list.mockResolvedValueOnce({ items: [employee('2', '0')], total: 1, canManage: false });
    deptId.value = '77';
    await vi.waitFor(() => expect(root.textContent).toContain('Employee 2'));
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ deptId: '77', page: 1 }));
    expect(body.scrollTop).toBe(0);
    expect(body.scrollLeft).toBe(180);
  });

  it('shows local unassigned personnel and sends only the organization assignment', async () => {
    granted.value = ['system:dept:members', 'system:user:list'];
    const person = {
      ...employee('3', accountId),
      local: true,
      primaryIdentityId: '0',
      sourceName: '',
    };
    api.departments.mockResolvedValue([
      { id: '1', pid: '0', name: 'Head office', status: 1, identitySourceId: '0' },
      { id: '9', pid: '0', name: 'Directory department', status: 1, identitySourceId: '8' },
    ]);
    api.primary.mockResolvedValue(undefined);
    const { root } = await mountEmployees([person], { canManage: true, unassigned: true });
    expect(api.list).toHaveBeenCalledWith(
      expect.objectContaining({ unassigned: true, deptId: undefined }),
    );
    expect(root.textContent).toContain('identity.employees.localSource');
    expect(root.textContent).toContain('identity.employees.unassigned');
    expect(root.textContent).not.toContain('identity.employees.associate');
    const assign = [...root.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('identity.employees.setDepartment'),
    );
    assign?.click();
    await vi.waitFor(() => expect(api.departments).toHaveBeenCalledOnce());
    await nextTick();
    document
      .querySelector<HTMLElement>('.ant-modal .ant-select-selector')
      ?.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await vi.waitFor(() =>
      expect(document.querySelector('.ant-select-dropdown')?.textContent).toContain('Head office'),
    );
    expect(document.querySelector('.ant-select-dropdown')?.textContent).not.toContain(
      'Directory department',
    );
    const department = [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')].find(
      (option) => option.textContent?.includes('Head office'),
    );
    department?.click();
    await nextTick();
    document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')?.click();
    await vi.waitFor(() =>
      expect(api.primary).toHaveBeenCalledWith({ id: '3', version: 1, deptId: '1' }),
    );
    expect(api.associate).not.toHaveBeenCalled();
  });
  it('keeps provisioning status visible without account-list permission', async () => {
    granted.value = ['system:dept:members'];
    const { root } = await mountEmployees([employee('1', accountId), employee('2', '0')]);
    expect(root.textContent).toContain('identity.employees.opened');
    expect(root.textContent).toContain('identity.employees.notOpened');
    expect(root.querySelectorAll('a[href]')).toHaveLength(0);
    expect(api.list).toHaveBeenCalledWith(expect.objectContaining({ deptId: '42' }));
  });

  it('links to the exact account from a unified personnel record', async () => {
    granted.value = ['system:dept:members', 'system:user:list'];
    const { root, router } = await mountEmployees([employee('1', accountId), employee('2', '0')]);
    const links = root.querySelectorAll<HTMLAnchorElement>('a[href]');
    expect(links).toHaveLength(1);
    expect(links[0]?.getAttribute('href')).toContain(`/system/user?userId=${accountId}`);
    links[0]?.click();
    await vi.waitFor(() => expect(router.currentRoute.value.query.userId).toBe(accountId));
    expect(router.currentRoute.value.query.pageKey).toBe('/system/user');
    expect(api.primary).not.toHaveBeenCalled();
    expect(api.associate).not.toHaveBeenCalled();
    granted.value = ['system:dept:members'];
    await nextTick();
    expect(root.querySelectorAll('a[href]')).toHaveLength(0);
  });

  it('does not fetch or render employee accounts without employee-list permission', async () => {
    granted.value = ['system:user:list'];
    const { root } = await mountEmployees([employee('1', accountId)]);
    expect(api.list).not.toHaveBeenCalled();
    expect(root.textContent).toContain('identity.employees.noPermission');
    expect(root.querySelectorAll('a[href]')).toHaveLength(0);
  });
});
