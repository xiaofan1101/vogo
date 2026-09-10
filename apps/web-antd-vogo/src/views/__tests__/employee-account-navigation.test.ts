import type { Employee } from '#/api/system/identity-source';

import { createApp, nextTick, ref } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({ list: vi.fn(), primary: vi.fn(), associate: vi.fn() }));
const granted = ref<string[]>([]);
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => granted.value.includes(code)),
  }),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/system/identity-source', () => ({
  getEmployeesApi: api.list,
  setEmployeePrimaryApi: api.primary,
  associateEmployeeApi: api.associate,
}));

import DirectoryEmployees from '../system/dept/employees.vue';

const accountId = '9007199254740993';
const employee = (id: string, userIds: string[]): Employee => ({
  id,
  userIds,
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

async function mountEmployees(items: Employee[]) {
  api.list.mockResolvedValue({ items, total: items.length, canManage: false });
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
  const app = createApp(DirectoryEmployees, { deptId: '42' });
  app.use(router).use(Antd).mount(root);
  cleanups.push(() => {
    app.unmount();
    root.remove();
  });
  await nextTick();
  await nextTick();
  return { root, router };
}

describe('employee account navigation', () => {
  it('keeps provisioning status visible without account-list permission', async () => {
    granted.value = ['system:identity-source:list'];
    const { root } = await mountEmployees([employee('1', [accountId]), employee('2', [])]);
    expect(root.textContent).toContain('identity.employees.opened');
    expect(root.textContent).toContain('identity.employees.notOpened');
    expect(root.querySelectorAll('a[href]')).toHaveLength(0);
    expect(api.list).toHaveBeenCalledWith(expect.objectContaining({ deptId: '42' }));
  });

  it('links to the exact account once when multiple identities bind the same account', async () => {
    granted.value = ['system:identity-source:list', 'system:user:list'];
    const { root, router } = await mountEmployees([
      employee('1', [accountId, accountId]),
      employee('2', []),
    ]);
    const links = root.querySelectorAll<HTMLAnchorElement>('a[href]');
    expect(links).toHaveLength(1);
    expect(links[0]?.getAttribute('href')).toContain(`/system/user?userId=${accountId}`);
    links[0]?.click();
    await vi.waitFor(() => expect(router.currentRoute.value.query.userId).toBe(accountId));
    expect(router.currentRoute.value.query.pageKey).toBe('/system/user');
    expect(api.primary).not.toHaveBeenCalled();
    expect(api.associate).not.toHaveBeenCalled();
    granted.value = ['system:identity-source:list'];
    await nextTick();
    expect(root.querySelectorAll('a[href]')).toHaveLength(0);
  });

  it('does not fetch or render employee accounts without employee-list permission', async () => {
    granted.value = ['system:user:list'];
    const { root } = await mountEmployees([employee('1', [accountId])]);
    expect(api.list).not.toHaveBeenCalled();
    expect(root.textContent).toContain('identity.employees.noPermission');
    expect(root.querySelectorAll('a[href]')).toHaveLength(0);
  });
});
