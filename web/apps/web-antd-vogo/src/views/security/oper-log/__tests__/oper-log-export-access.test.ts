import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import OperLogPage from '../index.vue';

const api = vi.hoisted(() => ({ codes: [] as string[], list: vi.fn() }));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => api.codes.includes(code)),
  }),
}));
vi.mock('#/api/system/oper-log', () => ({
  getOperLogListApi: api.list,
  getOperLogModulesApi: vi.fn(async () => ({ items: [] })),
}));
vi.mock('#/api/system/operations', () => ({
  previewExportTaskApi: vi.fn().mockResolvedValue({ total: 5, confirmRequired: false }),
  createExportTaskApi: vi.fn(),
}));
vi.mock('#/api/system/deleted-data', () => ({}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function exportAllowedWith(codes: string[]) {
  api.codes = codes;
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(OperLogPage) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  host.querySelector<HTMLButtonElement>('[data-test=table-export]')!.click();
  await flush();
  const item = [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')].find((x) =>
    x.textContent?.includes('operations.common.exportAll'),
  )!;
  return item.querySelector('[title]')?.getAttribute('title') !== 'operations.common.exportDenied';
}

beforeEach(() => {
  api.list.mockResolvedValue({ items: [], total: 0 });
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

// 按筛选条件导出见 oper-log-page.test.ts；这里只管入口：需同时有导出与查看操作日志权限。
describe('operation log export access', () => {
  it.each([
    [['system:export:create', 'security:oper-log:list'], true],
    [['system:export:create'], false],
    [['security:oper-log:list'], false],
  ])('with %j allows full export: %s', async (codes, shown) => {
    expect(await exportAllowedWith(codes)).toBe(shown);
  });
});
