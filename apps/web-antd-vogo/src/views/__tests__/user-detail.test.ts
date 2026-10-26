import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import UserDetail from '../system/user/detail.vue';

vi.mock('#/locales', () => ({ $t: (key: string) => key }));

afterEach(() => {
  document.body.innerHTML = '';
});

describe('user detail', () => {
  it('shows the account read-only, including roles and posts', async () => {
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({
      render: () =>
        h(UserDetail, {
          open: true,
          record: {
            createdAt: '2026-10-25 10:00:00',
            deptName: '技术部',
            email: 'li@example.com',
            id: '7',
            lastLoginAt: '2026-10-26 09:30:00',
            phone: '13800000000',
            postNames: ['开发'],
            realName: '李四',
            roleNames: ['普通用户', '审计员'],
            status: 1,
            username: 'lisi',
          } as never,
        }),
    });
    app.use(Antd);
    app.mount(host);
    for (let n = 0; n < 4; n++) await nextTick();
    const text = document.body.textContent ?? '';
    for (const value of [
      'lisi',
      '李四',
      '技术部',
      '普通用户',
      '审计员',
      '开发',
      'li@example.com',
      '2026-10-26 09:30:00',
    ]) {
      expect(text).toContain(value);
    }
    expect(document.querySelector('.ant-drawer input')).toBeNull();
    app.unmount();
  });
});
