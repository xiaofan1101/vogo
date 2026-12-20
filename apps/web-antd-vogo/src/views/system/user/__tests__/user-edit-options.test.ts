import type { UserApi } from '#/api/system/user';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import UserEdit from '../edit.vue';

const api = vi.hoisted(() => ({
  codes: [] as string[],
  dept: vi.fn(),
  edit: vi.fn(),
  post: vi.fn(),
  role: vi.fn(),
}));
vi.mock('#/locales', () => ({
  $t: (key: string, args?: Record<string, string>) => args?.names ?? key,
}));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { tenantId: 'tenant_a' } }) }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.includes(code)),
  }),
}));
vi.mock('#/api/system/dept', () => ({ getDeptListApi: api.dept }));
vi.mock('#/api/system/post', () => ({ getPostListApi: api.post }));
vi.mock('#/api/system/role', () => ({ getRoleListApi: api.role }));
vi.mock('#/api/system/user', () => ({ createUserApi: api.edit, updateUserApi: api.edit }));
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn().mockResolvedValue({ items: {} }),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountEdit(record?: Partial<UserApi.Item>) {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(UserEdit, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
        record: record as undefined | UserApi.Item,
      }),
  });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  open.value = true;
  await flush();
  return open;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  api.codes = [];
});

describe('user edit options', () => {
  it('opens without loading options the user may not list', async () => {
    await mountEdit();
    expect(api.dept).not.toHaveBeenCalled();
    expect(api.role).not.toHaveBeenCalled();
    expect(api.post).not.toHaveBeenCalled();
    expect(document.querySelector('.ant-drawer')).not.toBeNull();
  });

  it('ignores stale department names after closing and reopening the editor', async () => {
    api.codes = ['system:dept:list'];
    let finishFirst!: (items: { id: string; name: string }[]) => void;
    api.dept
      .mockReturnValueOnce(
        new Promise((resolve) => {
          finishFirst = resolve;
        }),
      )
      .mockResolvedValueOnce([{ id: '2', name: 'Current', status: 1 }]);
    const open = await mountEdit({ id: '5', username: 'alice', deptId: '2', status: 1 });
    document.querySelector<HTMLButtonElement>('.more-toggle')!.click();
    await flush();
    expect(document.querySelector('.more-toggle')!.getAttribute('aria-expanded')).toBe('true');
    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-default')!.click();
    await flush();
    expect(open.value).toBe(false);
    open.value = true;
    await flush();
    finishFirst([{ id: '2', name: 'Outdated' }]);
    await flush();
    expect(document.querySelector('.more-toggle')!.getAttribute('aria-expanded')).toBe('false');
    expect(document.querySelector('.user-review')?.textContent).toContain('Current');
    expect(document.querySelector('.user-review')?.textContent).not.toContain('Outdated');
  });

  it('selects several posts and saves them as a list', async () => {
    api.codes = ['system:post:list'];
    api.post.mockResolvedValue({
      items: [
        { id: '11', name: '开发' },
        { id: '12', name: '测试' },
      ],
      total: 2,
    });
    await mountEdit({
      deptId: '0',
      id: '5',
      postIds: '11,12',
      roleIds: [],
      status: 1,
      username: 'alice',
    });
    expect(api.post).toHaveBeenCalled();
    const postField = [...document.querySelectorAll('.ant-form-item')].find((item) =>
      item.textContent?.includes('system.texts.post'),
    )!;
    expect(postField.querySelector('.ant-select-multiple')).not.toBeNull();
    expect(postField.textContent).toContain('开发');
    expect(postField.textContent).toContain('测试');
  });

  it('lets a local account belong only to an enabled local department', async () => {
    api.codes = ['system:dept:list'];
    api.dept.mockResolvedValue([
      {
        children: [
          { id: '2', identitySourceId: '9', name: '同步部门', status: 1 },
          { id: '3', identitySourceId: '0', name: '停用部门', status: 2 },
        ],
        id: '1',
        identitySourceId: '0',
        name: '总部',
        status: 1,
      },
    ]);
    await mountEdit();
    const disabledIn = async (selector: string) => {
      document
        .querySelector<HTMLElement>(`${selector} .ant-select-selector`)!
        .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
      await flush();
      const dropdowns = document.querySelectorAll('.ant-select-dropdown');
      const nodes = dropdowns[dropdowns.length - 1]!.querySelectorAll('.ant-select-tree-treenode');
      return [...nodes]
        .filter((node) => node.classList.contains('ant-select-tree-treenode-disabled'))
        .map((node) => node.textContent?.trim());
    };
    expect(await disabledIn('[data-test="user-dept"]')).toEqual(['同步部门', '停用部门']);
    expect(await disabledIn('[data-test="user-dept-scope"]')).toEqual([]);
  });
  it('keeps a checked parent as the visible department instead of its children', async () => {
    api.codes = ['system:dept:list'];
    api.dept.mockResolvedValue([
      {
        children: [
          { id: '2', identitySourceId: '0', name: '研发', status: 1 },
          { id: '3', identitySourceId: '0', name: '市场', status: 1 },
        ],
        id: '1',
        identitySourceId: '0',
        name: '总部',
        status: 1,
      },
    ]);
    await mountEdit({
      deptId: '0',
      deptScopeIds: ['1'],
      id: '5',
      roleIds: [],
      status: 1,
      username: 'alice',
    });
    const selected = [
      ...document.querySelectorAll('[data-test="user-dept-scope"] .ant-select-selection-item'),
    ].map((item) => item.textContent?.trim());
    expect(selected).toEqual(['总部']);
  });

  it('saves the extra departments whose data the account may additionally view', async () => {
    api.codes = ['system:dept:list'];
    api.dept.mockResolvedValue([
      {
        children: [
          { id: '2', identitySourceId: '0', name: '研发', status: 1 },
          { id: '4', identitySourceId: '0', name: '财务', status: 1 },
        ],
        id: '1',
        identitySourceId: '0',
        name: '总部',
        status: 1,
      },
      { id: '3', identitySourceId: '0', name: '市场', status: 1 },
    ]);
    api.edit.mockResolvedValue({});
    await mountEdit();
    expect(
      document.querySelector('[data-test="user-dept-scope"] .ant-select-selection-placeholder')
        ?.textContent,
    ).toBe('system.texts.selectADepartment');
    const help = document
      .querySelector('[data-test="user-dept-scope"]')!
      .closest('.ant-form-item')!
      .querySelector('.ant-form-item-tooltip .anticon')!;
    help.dispatchEvent(new MouseEvent('mouseenter', { bubbles: true }));
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain(
        'system.texts.canAdditionallyViewDataFromSelectedDepartmentsAndTheirSubdepartments',
      ),
    );
    cleanup.splice(0).forEach((dispose) => dispose());

    await mountEdit({
      deptId: '0',
      deptScopeIds: ['2', '3'],
      id: '5',
      roleIds: [],
      status: 1,
      username: 'alice',
    });
    const field = document
      .querySelector('[data-test="user-dept-scope"]')!
      .closest('.ant-form-item')!;
    expect(field.querySelector('.ant-form-item-label')?.textContent?.trim()).toBe(
      'system.texts.visibleDepartments',
    );
    const selected = [...field.querySelectorAll('.ant-select-selection-item')].map((item) =>
      item.textContent?.trim(),
    );
    expect(selected).toEqual(['研发', '市场']);
    const scope = document.querySelector('.user-review')!.textContent;
    expect(scope).toContain('研发');
    expect(scope).toContain('市场');
    expect(scope).not.toContain('财务');

    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();
    expect(api.edit).toHaveBeenCalledWith(
      expect.objectContaining({ deptScopeIds: ['2', '3'], id: '5' }),
    );
  });

  it('shows the opened record even when an option list fails to load', async () => {
    api.codes = ['system:dept:list'];
    api.dept.mockRejectedValue(new Error('offline'));
    await mountEdit({ deptId: '0', id: '7', roleIds: [], status: 1, username: 'bob' });
    const username = document.querySelector<HTMLInputElement>('.ant-drawer input');
    expect(username?.value).toBe('bob');
  });
});
