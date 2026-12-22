import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import LoginLogPage from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canView: () => true, ready: { value: true } }),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({
  useRoute: () => ({ query: {} }),
  useRouter: () => ({ push: vi.fn() }),
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => false }) }));
vi.mock('#/api/system/login-log', () => ({
  getLoginLogListApi: api.list,
}));
vi.mock('#/api/system/operations', () => ({ createExportTaskApi: vi.fn() }));
vi.mock('#/components/history-range-picker.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.default?.()]);
    },
  },
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('login log filters', () => {
  it('filters failed logins by the status the server records', async () => {
    api.list.mockResolvedValue({
      items: [
        { id: '1', ip: '10.0.0.1', loginTime: '2026-12-08 09:00:00', status: 2, username: 'eve' },
      ],
      total: 1,
    });
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({ render: () => h(LoginLogPage) });
    app.use(Antd);
    app.directive('access', {});
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    await flush();
    expect(document.querySelector('.ant-table-tbody .ant-tag-red')?.textContent?.trim()).toBe(
      'system.texts.failed',
    );

    const status = [...document.querySelectorAll<HTMLElement>('.ant-form-item')].find(
      (item) => item.querySelector('label')?.textContent?.trim() === 'system.texts.status',
    )!;
    status
      .querySelector('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
      .find((option) => option.textContent?.trim() === 'system.texts.failed')!
      .click();
    await flush();
    document.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    await flush();

    // 后端登录失败记为 2（login_log.go loginLogStatus），0 会被当成不筛选。
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, status: 2 }));
  });
});
