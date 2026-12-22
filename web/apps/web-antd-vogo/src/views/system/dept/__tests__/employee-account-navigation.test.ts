import type { Employee, EmployeeDepartment } from '#/api/system/employee';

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
  previewExport: vi.fn(),
  createExport: vi.fn(),
}));
const granted = ref<string[]>([]);
vi.mock('@vben/stores', () => ({ useAccessStore: () => ({ browserSession: '' }) }));
vi.mock('#/api/core/field-access', () => ({ getFieldAccessApi: vi.fn() }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => granted.value.includes(code)),
  }),
}));
vi.mock('#/api/system/dept', () => ({ DEPT_PAGE_SIZE: 100, getDeptListApi: api.departments }));
vi.mock('#/api/system/operations', () => ({
  previewExportTaskApi: api.previewExport,
  createExportTaskApi: api.createExport,
}));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, number | string>) => {
    if (key === 'core.list.separator') return ', ';
    if (key === 'core.text.labelValue') return `${params?.label}: ${params?.value}`;
    if (key === 'core.text.withNote') return `${params?.text} (${params?.note})`;
    return params?.count === undefined ? key : `${key} ${params.count}`;
  },
}));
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
function membership(deptId: string, deptName: string, sourceId = '1'): EmployeeDepartment {
  return {
    deptId,
    deptName,
    externalDeptId: `ext-${sourceId}-${deptId}`,
    identityId: sourceId,
    sourceId,
    sourceName: `Source ${sourceId}`,
    status: 'active',
  };
}

function button(root: Element, label: string) {
  const match = [...root.querySelectorAll('button')].find(
    (item) => item.textContent?.trim() === label,
  );
  if (!match) throw new Error(`Missing button ${label}`);
  return match;
}

async function summaryTooltip(row: Element) {
  const cell = row.querySelectorAll('td')[3]!;
  cell.firstElementChild!.dispatchEvent(new MouseEvent('mouseenter'));
  await vi.waitFor(() => expect(document.querySelector('.ant-tooltip-inner')).not.toBeNull());
  return document.querySelector('.ant-tooltip-inner')!.textContent;
}

async function openDetail(row: Element) {
  button(row, 'common.detail').click();
  await vi.waitFor(() => expect(document.querySelector('.ant-drawer-body section')).not.toBeNull());
  const sections = [...document.querySelectorAll('.ant-drawer-body section')];
  return sections.map((section) => ({
    title: section.querySelector('h4')?.textContent?.trim(),
    text: section.textContent ?? '',
    names: [...section.querySelectorAll('li')].map((li) =>
      li.querySelector('span')?.textContent?.trim(),
    ),
    tags: [...section.querySelectorAll('.ant-tag')].map((tag) => tag.textContent?.trim()),
  }));
}

const cleanups: (() => void)[] = [];
afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  granted.value = [];
  vi.clearAllMocks();
});

async function mountEmployees(
  items: Employee[],
  options: { canManage?: boolean; sourceId?: string; split?: boolean; unassigned?: boolean } = {},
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
  const deptId = ref(options.unassigned || options.sourceId ? undefined : '42');
  const sourceId = ref(options.sourceId);
  const app = createApp(() =>
    h(DirectoryEmployees, {
      deptId: deptId.value,
      sourceId: sourceId.value,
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
  return { deptId, root, router, sourceId };
}

describe('employee department summary and details', () => {
  it('opens a single local membership by name without expanding or reloading the department list', async () => {
    granted.value = ['system:dept:members', 'system:user:list'];
    const person = {
      ...employee('1', accountId),
      local: true,
      primaryIdentityId: '0',
      primaryMode: 'manual',
      primaryDeptId: '42',
      departments: [{ ...membership('42', 'HQ', '0'), externalDeptId: '' }],
    };
    const { root } = await mountEmployees([person], { split: true });
    const row = root.querySelector('.ant-table-row')!;
    expect(row.textContent).toContain('HQ');
    expect(row.querySelector('.ant-table-row-expand-icon')).toBeNull();
    expect(row.textContent).not.toContain('identity.employees.moreDepartments');
    expect(row.textContent).not.toContain('identity.employees.setDepartment');
    const body = root.querySelector<HTMLElement>('.ant-table-content')!;
    body.scrollTop = 230;
    body.scrollLeft = 80;
    button(row, 'Employee 1').click();
    await vi.waitFor(() =>
      expect(document.querySelector('.ant-drawer-body')?.textContent).toContain('HQ'),
    );
    const drawer = document.querySelector('.ant-drawer')!;
    expect(drawer.textContent).toContain('identity.employees.localSource');
    expect(drawer.querySelector('a')?.getAttribute('href')).toContain(`userId=${accountId}`);
    granted.value = ['system:dept:members'];
    await nextTick();
    expect(drawer.querySelector('a')).toBeNull();
    drawer.querySelector<HTMLButtonElement>('.ant-drawer-close')!.click();
    await vi.waitFor(() => expect(document.querySelector('.ant-drawer-open')).toBeNull());
    expect(root.querySelectorAll('.ant-table-row')).toHaveLength(1);
    expect([body.scrollTop, body.scrollLeft]).toEqual([230, 80]);
    expect(api.list).toHaveBeenCalledOnce();
  });

  it('counts visible active departments once and groups every source mapping by department in read-only source details', async () => {
    granted.value = ['system:dept:members'];
    const person = {
      ...employee('2', accountId),
      primaryDeptId: '8',
      primaryMode: 'upstream',
      departments: [
        membership('2', 'Sales'),
        membership('8', 'Research'),
        membership('2', 'Sales', '3'),
        membership('8', 'Research', '3'),
        { ...membership('9', 'Former'), status: 'missing' },
        { ...membership('0', ''), status: 'unresolved' },
      ],
    };
    const { root, sourceId } = await mountEmployees([person], { sourceId: '3' });
    expect(api.list).toHaveBeenCalledWith(
      expect.objectContaining({ sourceId: '3', deptId: undefined }),
    );
    const row = root.querySelector('.ant-table-row')!;
    expect(row.textContent).toContain('Research');
    expect(row.textContent).toContain('identity.employees.moreDepartments 1');
    expect(row.textContent).toContain('identity.employees.states.unresolved');
    expect(row.textContent).not.toContain('identity.employees.setPrimary');
    expect(row.textContent).not.toContain('identity.employees.associate');
    expect(row.textContent).not.toContain('ext-');
    expect(await summaryTooltip(row)).toBe('Research, Sales');
    const [memberships, others] = await openDetail(row);
    // 列表写「另 1 个部门」，详情按部门计 2 个；两个来源映射到主部门时只标一次。
    expect(memberships).toMatchObject({
      title: 'identity.employees.memberships (2)',
      names: ['Research', 'Sales'],
    });
    expect(
      memberships!.tags.filter((tag) => tag === 'identity.employees.primaryDept'),
    ).toHaveLength(1);
    for (const id of ['ext-1-8', 'ext-3-8', 'ext-1-2', 'ext-3-2']) {
      expect(memberships!.text).toContain(id);
    }
    expect(others).toMatchObject({
      title: 'identity.employees.otherMemberships (2)',
      names: ['—', 'Former'],
      tags: ['identity.employees.states.unresolved', 'identity.employees.states.missing'],
    });
    expect(others!.text).toContain('ext-1-0');
    expect(others!.text).toContain('ext-1-9');
    const drawer = document.querySelector('.ant-drawer-body')!;
    expect(drawer.textContent).toContain('identity.employees.modes.upstream');
    expect(drawer.querySelector('a')).toBeNull();
    sourceId.value = '4';
    await vi.waitFor(() => expect(document.querySelector('.ant-drawer-open')).toBeNull());
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ sourceId: '4' }));
  });

  it('does not infer a primary department or report unassigned for a pending choice', async () => {
    granted.value = ['system:dept:members'];
    const person = {
      ...employee('4', '0'),
      departments: [membership('5', 'Sales'), membership('8', 'Research')],
    };
    const { root } = await mountEmployees([person], { canManage: true, split: true });
    const row = root.querySelector('.ant-table-row')!;
    expect(row.textContent).toContain('identity.employees.primaryPending');
    expect(row.textContent).toContain('identity.employees.departmentCount 2');
    expect(row.textContent).not.toContain('identity.employees.unassigned');
    expect(row.textContent).not.toContain('Sales');
    expect(row.textContent).toContain('identity.employees.setPrimary');
    expect(row.textContent).toContain('identity.employees.associate');
    // 长语言下标签会截断，悬停时要能看到完整状态。
    expect(await summaryTooltip(row)).toBe('identity.employees.primaryPending: Sales, Research');
    const sections = await openDetail(row);
    expect(sections).toHaveLength(1);
    expect(sections[0]).toMatchObject({
      title: 'identity.employees.memberships (2)',
      names: ['Sales', 'Research'],
    });
    expect(sections[0]!.tags).not.toContain('identity.employees.primaryDept');
    expect(api.primary).not.toHaveBeenCalled();
  });

  it('shows the unassigned status on hover and lists unmapped records apart from memberships', async () => {
    granted.value = ['system:dept:members'];
    const person = {
      ...employee('6', '0'),
      departments: [{ ...membership('0', ''), status: 'unresolved' }],
    };
    const { root } = await mountEmployees([person], { sourceId: '3' });
    const row = root.querySelector('.ant-table-row')!;
    expect(row.textContent).toContain('identity.employees.unassigned');
    expect(row.textContent).toContain('identity.employees.states.unresolved');
    expect(await summaryTooltip(row)).toBe('identity.employees.unassigned');
    const [memberships, others] = await openDetail(row);
    expect(memberships).toMatchObject({ title: 'identity.employees.memberships (0)', names: [] });
    expect(memberships!.text).toContain('common.noData');
    expect(others).toMatchObject({
      title: 'identity.employees.otherMemberships (1)',
      tags: ['identity.employees.states.unresolved'],
    });
  });

  it('keeps an inaccessible primary department distinct from an unassigned member', async () => {
    granted.value = ['system:dept:members'];
    const person = {
      ...employee('5', accountId),
      displayName: '',
      username: '',
      primaryDeptId: '9007199254740995',
      primaryMode: 'manual',
    };
    const { root } = await mountEmployees([person], { sourceId: '3' });
    const row = root.querySelector('.ant-table-row')!;
    expect(row.textContent).not.toContain('identity.employees.unassigned');
    button(row, 'common.detail').click();
    await vi.waitFor(() => expect(document.querySelector('.ant-drawer-body')).not.toBeNull());
    const drawer = document.querySelector('.ant-drawer-body')!;
    expect(drawer.textContent).not.toContain('identity.employees.unassigned');
    expect(drawer.textContent).not.toContain(person.primaryDeptId);
    expect(drawer.textContent).not.toContain(accountId);
    expect(drawer.querySelector('a')).toBeNull();
  });
});

describe('employee department scope', () => {
  const switchSelector = '[role="switch"][aria-label="identity.employees.deptOnly"]';

  it('keeps submitted filters without applying an unfinished keyword when the scope changes', async () => {
    granted.value = ['system:dept:members'];
    const { root } = await mountEmployees([], { split: true });
    const input = root.querySelector<HTMLInputElement>('.ant-input-search input')!;
    input.value = 'Ada';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();
    root.querySelector<HTMLInputElement>('.ant-checkbox-wrapper input')!.click();
    await vi.waitFor(() =>
      expect(api.list.mock.lastCall![0]).toMatchObject({ keyword: 'Ada', pending: true }),
    );
    input.value = 'Bea';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();
    root.querySelector<HTMLButtonElement>(switchSelector)!.click();
    await vi.waitFor(() =>
      expect(api.list.mock.lastCall![0]).toMatchObject({
        keyword: 'Ada',
        pending: true,
        deptOnly: true,
      }),
    );
    expect(input.value).toBe('Bea');
  });

  it('starts with descendants, resets the page and selection on toggle and resets the switch on a new department', async () => {
    granted.value = ['system:dept:members'];
    const items = Array.from({ length: 11 }, (_, index) => employee(String(index + 1), '0'));
    const { root, deptId } = await mountEmployees(items, { split: true });
    const toggle = root.querySelector<HTMLButtonElement>(switchSelector)!;
    expect(toggle.getAttribute('aria-checked')).toBe('false');
    expect(api.list.mock.lastCall![0].deptOnly).toBeUndefined();
    root.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    await vi.waitFor(() => expect(api.list.mock.lastCall![0].page).toBe(2));
    root.querySelector<HTMLInputElement>('.ant-table-row input[type="checkbox"]')!.click();
    await nextTick();
    expect(root.querySelector('.ant-table-row-selected')).not.toBeNull();
    api.list.mockResolvedValueOnce({ items: [items[10]], total: 1, canManage: false });
    toggle.click();
    await vi.waitFor(() =>
      expect(api.list).toHaveBeenLastCalledWith(
        expect.objectContaining({ deptId: '42', deptOnly: true, page: 1 }),
      ),
    );
    expect(root.querySelector('.ant-table-row-selected')).toBeNull();
    deptId.value = '77';
    await nextTick();
    expect(toggle.getAttribute('aria-checked')).toBe('false');
    expect(api.list.mock.lastCall![0].deptId).toBe('77');
    expect(api.list.mock.lastCall![0].deptOnly).toBeUndefined();
    deptId.value = undefined;
    await nextTick();
    expect(root.querySelector(switchSelector)).toBeNull();
  });

  it('keeps the chosen department scope for export all and reloads descendants when switched off', async () => {
    granted.value = ['system:dept:members', 'system:export:create'];
    api.previewExport.mockResolvedValue({ total: 1, confirmRequired: false });
    const { root } = await mountEmployees([employee('1', '0')], { split: true });
    const toggle = root.querySelector<HTMLButtonElement>(switchSelector)!;
    toggle.click();
    await nextTick();
    await vi.waitFor(() => expect(root.querySelector('[data-test="table-export"]')).not.toBeNull());
    root.querySelector<HTMLButtonElement>('[data-test="table-export"]')!.click();
    await vi.waitFor(() => expect(document.querySelector('.ant-dropdown-menu')).not.toBeNull());
    const exportAll = [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')].find(
      (item) => item.textContent?.includes('operations.common.exportAll'),
    )!;
    exportAll.click();
    await vi.waitFor(() =>
      expect(api.createExport).toHaveBeenCalledWith(
        'employee',
        { deptId: '42', deptOnly: true },
        false,
      ),
    );
    toggle.click();
    await vi.waitFor(() => expect(api.list.mock.lastCall![0].deptOnly).toBeUndefined());
  });

  it.each([{ unassigned: true }, { sourceId: '3' }])(
    'hides the switch outside a department (%o)',
    async (options) => {
      granted.value = ['system:dept:members'];
      const { root } = await mountEmployees([], options);
      expect(root.querySelector(switchSelector)).toBeNull();
      expect(api.list.mock.lastCall![0].deptOnly).toBeUndefined();
    },
  );
});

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
    granted.value = ['system:dept:list', 'system:dept:members', 'system:user:list'];
    const person = {
      ...employee('3', accountId),
      local: true,
      primaryIdentityId: '0',
      sourceName: '',
    };
    api.departments.mockResolvedValue({
      items: [
        { id: '1', pid: '0', name: 'Head office', status: 1, identitySourceId: '0' },
        { id: '9', pid: '0', name: 'Directory department', status: 1, identitySourceId: '8' },
      ],
      total: 2,
    });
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
    await nextTick();
    // 部门在打开选择框时才取顶层一批；目录同步的部门显示但不能选。
    expect(api.departments).not.toHaveBeenCalled();
    document
      .querySelector<HTMLElement>('.ant-modal .ant-select-selector')
      ?.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await vi.waitFor(() =>
      expect(document.querySelector('.ant-select-dropdown')?.textContent).toContain('Head office'),
    );
    expect(api.departments).toHaveBeenCalledWith({ page: 1, pageSize: 100 });
    const nodes = [...document.querySelectorAll<HTMLElement>('.ant-select-tree-treenode')];
    expect(
      nodes
        .find((node) => node.textContent?.includes('Directory department'))
        ?.classList.contains('ant-select-tree-treenode-disabled'),
    ).toBe(true);
    nodes
      .find((node) => node.textContent?.includes('Head office'))
      ?.querySelector<HTMLElement>('.ant-select-tree-node-content-wrapper')
      ?.click();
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
