import { createApp, h, nextTick, ref } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import RoleMembers from '../system/role/members.vue';

const api = vi.hoisted(() => ({
  add: vi.fn(),
  codes: [] as string[],
  remove: vi.fn(),
  userList: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.includes(code)),
  }),
}));
vi.mock('#/api/system/role', () => ({
  addRoleMembersApi: api.add,
  removeRoleMembersApi: api.remove,
}));
vi.mock('#/api/system/user', () => ({ getUserListApi: api.userList }));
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

// 抽屉在 open 由关到开时才加载成员，与页面里的用法一致。
async function mountMembers() {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(RoleMembers, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
        role: { id: '5', name: '运营' },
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

const member = { deptName: '研发部', id: '42', realName: '张三', status: 1, username: 'zhangsan' };

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
  api.codes = [];
});

describe('role members', () => {
  it('lists the users who hold the role', async () => {
    api.userList.mockResolvedValue({ items: [member], total: 1 });
    await mountMembers();
    expect(api.userList).toHaveBeenCalledWith(expect.objectContaining({ page: 1, roleId: '5' }));
    expect(document.body.textContent).toContain('zhangsan');
  });

  it('hides add and remove without the role edit permission', async () => {
    api.userList.mockResolvedValue({ items: [member], total: 1 });
    await mountMembers();
    expect(document.querySelector('[data-test="remove-member"]')).toBeNull();
    expect(document.querySelector('[data-test="add-members"]')).toBeNull();
  });

  it('removes a member after confirmation', async () => {
    api.codes = ['system:role:edit'];
    api.userList.mockResolvedValue({ items: [member], total: 1 });
    api.remove.mockResolvedValue({});
    vi.spyOn(Modal, 'confirm').mockImplementation((config) => {
      config.onOk?.();
      return { destroy: vi.fn(), update: vi.fn() };
    });
    await mountMembers();
    document.querySelector<HTMLButtonElement>('[data-test="remove-member"]')!.click();
    await flush();
    expect(api.remove).toHaveBeenCalledWith('5', ['42']);
    expect(api.userList).toHaveBeenCalledTimes(2);
  });
});
