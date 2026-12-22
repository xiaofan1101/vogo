import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import NoticeEdit from '../notice-edit.vue';

const api = vi.hoisted(() => ({ users: vi.fn(), edit: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => false }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/system/user', () => ({ getUserListApi: api.users }));
vi.mock('#/api/notification-center/notice', () => ({
  createNoticeApi: api.edit,
  updateNoticeApi: api.edit,
}));
vi.mock('#/api/notification-center', () => ({
  getMessageTemplatesApi: vi.fn(),
  getNotificationChannelOptionsApi: vi.fn(),
  getNotificationTemplatesApi: vi.fn(),
}));
vi.mock('#/views/notification-center/template-preview.vue', () => ({
  default: { render: () => null },
}));

const cleanup: (() => void)[] = [];
afterEach(() => {
  cleanup.splice(0).forEach((fn) => fn());
  document.body.innerHTML = '';
});

describe('notice edit modal', () => {
  // 没有用户列表权限时也要先按记录重置表单，否则「编辑」会不带 id 保存成一条新的全员公告。
  it('loads the edited record without the user list permission', async () => {
    const record = {
      id: '9007199254740991',
      title: '已发布的公告',
      content: '原内容',
      type: 1,
      targetType: 'users',
      targetIds: ['1'],
      status: 1,
      sort: 0,
      remark: '',
    };
    const host = document.createElement('div');
    document.body.append(host);
    const open = ref(false);
    const app = createApp({ render: () => h(NoticeEdit, { open: open.value, record } as never) });
    app.use(Antd);
    app.mount(host);
    cleanup.push(() => app.unmount());
    open.value = true;
    for (let i = 0; i < 3; i++) {
      await nextTick();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    const values = [...document.body.querySelectorAll<HTMLInputElement>('input')].map(
      (input) => input.value,
    );
    expect(values).toContain('已发布的公告');
    expect(api.users).not.toHaveBeenCalled();
  });
});
