import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import UserEdit from '../edit.vue';

const api = vi.hoisted(() => ({ edit: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { roles: [] } }) }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => false }) }));
vi.mock('#/api/system/dept', () => ({ DEPT_PAGE_SIZE: 100, getDeptListApi: vi.fn() }));
vi.mock('#/api/system/post', () => ({ getPostListApi: vi.fn() }));
vi.mock('#/api/system/role', () => ({ getRoleListApi: vi.fn() }));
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

async function mountNewUser() {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(UserEdit, { 'onUpdate:open': (value: boolean) => (open.value = value), open: open.value }),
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

// 收集测试期间没有被处理的 Promise 错误。
function collectUnhandledRejections() {
  const reasons: unknown[] = [];
  const collect = (reason: unknown) => reasons.push(reason);
  process.on('unhandledRejection', collect);
  cleanup.push(() => process.off('unhandledRejection', collect));
  return reasons;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('user edit validation', () => {
  it('stops at form validation without saving or leaving an unhandled error', async () => {
    const unhandled = collectUnhandledRejections();
    await mountNewUser();

    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();

    const errors = [...document.querySelectorAll('.ant-drawer .ant-form-item-explain-error')];
    expect(errors.map((error) => error.textContent?.trim())).toContain(
      'system.texts.enterAUsername',
    );
    expect(unhandled).toEqual([]);
    expect(api.edit).not.toHaveBeenCalled();
    expect(document.querySelector('.ant-drawer-footer .ant-btn-loading')).toBeNull();
  });
});
