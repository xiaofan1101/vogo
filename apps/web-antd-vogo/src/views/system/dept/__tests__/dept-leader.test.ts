import type { DeptApi } from '#/api/system/dept';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import DeptEdit from '../edit.vue';

const api = vi.hoisted(() => ({
  codes: [] as string[],
  deptList: vi.fn(),
  edit: vi.fn(),
  userList: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.includes(code)),
  }),
}));
vi.mock('#/api/system/dept', () => ({
  DEPT_PAGE_SIZE: 100,
  createDeptApi: api.edit,
  updateDeptApi: api.edit,
  getDeptListApi: api.deptList,
}));
vi.mock('#/api/system/user', () => ({ getUserListApi: api.userList }));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

// 弹窗在 open 由关到开时才加载数据，与页面里的用法一致。
async function mountEdit(record: DeptApi.Item) {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(DeptEdit, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
        record,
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
}

const record: DeptApi.Item = {
  createdAt: '',
  createdBy: '',
  createdByName: '',
  id: '7',
  leaderUserId: '42',
  leaderUserName: '张三',
  hasChildren: false,
  name: '研发部',
  pid: '0',
  remark: '',
  sort: 0,
  status: 1,
  updatedAt: '',
  updatedBy: '',
  updatedByName: '',
};

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  api.codes = [];
});

describe('department leader', () => {
  it('keeps the linked leader user when saving', async () => {
    api.codes = ['system:user:list'];
    api.deptList.mockResolvedValue({ items: [], total: 0 });
    api.edit.mockResolvedValue({});
    await mountEdit(record);
    const selections = [...document.querySelectorAll('.ant-select-selection-item')].map(
      (item) => item.textContent,
    );
    expect(selections).toContain('张三');
    [...document.querySelectorAll<HTMLButtonElement>('.ant-drawer-footer button')].at(-1)!.click();
    await flush();
    expect(api.edit).toHaveBeenCalledWith(expect.objectContaining({ leaderUserId: '42' }));
    expect(api.edit.mock.calls[0]![0]).not.toHaveProperty('leader');
  });

  it('shows the leader name without searching users when the user list is not allowed', async () => {
    api.deptList.mockResolvedValue({ items: [], total: 0 });
    await mountEdit(record);
    expect(document.body.textContent).toContain('张三');
    expect(api.userList).not.toHaveBeenCalled();
  });
});

describe('department edit modal', () => {
  it('shows the opened department even when the department tree fails to load', async () => {
    api.deptList.mockRejectedValue(new Error('offline'));
    await mountEdit(record);
    const nameField = [...document.querySelectorAll('.ant-form-item')].find((item) =>
      item.textContent?.includes('system.texts.departmentName'),
    );
    expect(nameField?.querySelector<HTMLInputElement>('input')?.value).toBe('研发部');
  });

  // 只能管理本部门及以下的管理员看不到自己范围根部门的上级，选择框不能显示一串编号。
  it('names a parent outside the data scope instead of showing its ID', async () => {
    api.codes = ['system:dept:list'];
    api.deptList.mockResolvedValue({ items: [], total: 0 });
    await mountEdit({ ...record, pid: '99' });
    // 上级按编号回显；查不到（不在数据范围内）时显示说明。
    expect(api.deptList).toHaveBeenCalledWith({ ids: ['99'] });
    const selections = [...document.querySelectorAll('.ant-select-selection-item')].map((item) =>
      item.textContent?.trim(),
    );
    expect(selections).toContain('system.texts.departmentOutsideDataScope');
    expect(selections).not.toContain('99');
  });
});
