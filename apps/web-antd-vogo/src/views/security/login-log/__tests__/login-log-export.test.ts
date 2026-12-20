import { createApp, h, nextTick } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import LoginLogPage from '../index.vue';

const api = vi.hoisted(() => ({
  codes: [] as string[],
  createExport: vi.fn(),
  list: vi.fn(),
  visible: true,
  push: vi.fn(),
}));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canView: () => api.visible, ready: { value: true } }),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('vue-router', () => ({
  useRoute: () => ({ query: {} }),
  useRouter: () => ({ push: api.push }),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => api.codes.includes(code)),
  }),
}));
vi.mock('#/api/system/login-log', () => ({
  getLoginLogListApi: api.list,
}));
vi.mock('#/api/system/operations', () => ({
  previewExportTaskApi: vi.fn().mockResolvedValue({ total: 5, confirmRequired: false }),
  createExportTaskApi: api.createExport,
}));
vi.mock('#/components/history-range-picker.vue', () => ({ default: { render: () => null } }));
vi.mock('#/api/system/deleted-data', () => ({}));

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
    (button) => button.textContent?.trim() === 'operations.common.export',
  );
}

beforeEach(() => {
  api.visible = true;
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
  it.each([[['system:export:create']], [['security:login-log:list']]])(
    'explains missing access without both export and view permissions (%j)',
    async (codes) => {
      api.codes = codes;
      const host = await mountPage();

      const info = vi.spyOn(message, 'info').mockImplementation(vi.fn());
      expect(exportButton(host)).toBeDefined();
      exportButton(host)!.click();
      await flush();
      const item = [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')].find(
        (x) => x.textContent?.includes('operations.common.exportAll'),
      )!;
      item.click();
      await flush();
      expect(info).toHaveBeenCalledWith('operations.common.exportDenied');
      info.mockRestore();
      expect(api.createExport).not.toHaveBeenCalled();
    },
  );

  it('omits the reason column and filter for ordinary log readers', async () => {
    api.codes = ['security:login-log:list', 'security:member-alert:list', 'system:export:create'];
    const host = await mountPage();
    expect(host.querySelector('[data-field="alertReason"]')).toBeNull();
    expect(host.textContent).not.toContain('security.center.reason');
  });
  it('requires field visibility in addition to the alert grant', async () => {
    api.codes = ['security:login-log:list', 'security:admin-alert:list'];
    api.visible = false;
    const host = await mountPage();
    expect(host.textContent).not.toContain('security.center.reason');
    expect(api.list).toHaveBeenCalledWith(expect.objectContaining({ alertReason: undefined }));
  });
  it('exports the filtered login logs as a background task', async () => {
    api.codes = [
      'system:export:list',
      'system:export:create',
      'security:login-log:list',
      'security:admin-alert:list',
    ];
    const host = await mountPage();
    const username = host.querySelector<HTMLInputElement>(
      'input[placeholder="system.texts.enterAUserName"]',
    )!;
    username.value = 'eve';
    username.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();

    host
      .querySelector('[data-field="alertReason"] .ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
      .find((option) => option.textContent?.trim() === 'security.center.both')!
      .click();
    await flush();
    host.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    await flush();
    username.value = 'unsubmitted';
    username.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    exportButton(host)!.click();
    await flush();

    await vi.waitFor(() => {
      const filtered = [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')].find(
        (x) => x.textContent?.includes('operations.common.exportFiltered'),
      );
      expect(filtered).toBeDefined();
      filtered!.click();
    });
    await vi.waitFor(() => expect(api.createExport).toHaveBeenCalled());
    expect(api.createExport).toHaveBeenCalledWith(
      'login_log',
      expect.objectContaining({ username: 'eve', alertReason: 'both' }),
      false,
    );
    expect(api.push).toHaveBeenCalledWith('/system/export-task');
  });
});
