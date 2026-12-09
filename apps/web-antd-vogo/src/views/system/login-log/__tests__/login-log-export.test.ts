import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import LoginLogPage from '../index.vue';

const api = vi.hoisted(() => ({
  codes: [] as string[],
  createExport: vi.fn(),
  list: vi.fn(),
  push: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: api.push }) }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => api.codes.includes(code)),
  }),
}));
vi.mock('#/api/system/login-log', () => ({
  cleanLoginLogApi: vi.fn(),
  deleteLoginLogApi: vi.fn(),
  getLoginLogListApi: api.list,
}));
vi.mock('#/api/system/operations', () => ({ createExportTaskApi: api.createExport }));
vi.mock('#/components/history-range-picker.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.actions?.(), slots.default?.()]);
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

async function mountPage() {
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
  return host;
}

function exportButton(host: HTMLElement) {
  return [...host.querySelectorAll<HTMLButtonElement>('button')].find(
    (button) => button.textContent?.trim() === 'operations.common.exportAll',
  );
}

beforeEach(() => {
  api.list.mockResolvedValue({ items: [], total: 0 });
  api.createExport.mockResolvedValue({});
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('login log export', () => {
  // 按当前筛选条件创建异步导出，需同时有导出与查看登录日志权限。
  it.each([[['system:export:create']], [['monitor:login-log:list']]])(
    'hides the export without both export and view permissions (%j)',
    async (codes) => {
      api.codes = codes;
      const host = await mountPage();

      expect(exportButton(host)).toBeUndefined();
    },
  );

  it('exports the filtered login logs as a background task', async () => {
    api.codes = ['system:export:create', 'monitor:login-log:list'];
    const host = await mountPage();
    const username = host.querySelector<HTMLInputElement>(
      'input[placeholder="system.texts.enterAUserName"]',
    )!;
    username.value = 'eve';
    username.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();

    exportButton(host)!.click();
    await flush();

    expect(api.createExport).toHaveBeenCalledWith(
      'login_log',
      expect.objectContaining({ username: 'eve' }),
    );
    expect(api.push).toHaveBeenCalledWith('/system/export-task');
  });
});
