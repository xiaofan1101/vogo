import { computed, createApp, h, nextTick, reactive } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import UserManagement from '../index.vue';

const api = vi.hoisted(() => ({
  codes: [] as string[],
  createExport: vi.fn(),
  import: vi.fn(),
  list: vi.fn(),
  push: vi.fn(),
  success: vi.fn(),
}));

vi.mock('#/api/request', () => ({ requestClient: { get: vi.fn(), post: vi.fn() } }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('vue-router', () => ({
  useRoute: () => reactive({ name: 'UserManagement', query: {} }),
  useRouter: () => ({ push: api.push, replace: vi.fn() }),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.every((code) => api.codes.includes(code)),
  }),
}));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/stores', () => ({ useUserStore: () => ({ userInfo: { roles: [], userId: '1' } }) }));
vi.mock('#/api/system/user', () => ({
  deleteUserApi: vi.fn(),
  getUserListApi: api.list,
  importUsersApi: api.import,
  lockUserApi: vi.fn(),
  resetUserPasswordApi: vi.fn(),
  setUserStatusApi: vi.fn(),
  unlockUserApi: vi.fn(),
}));
vi.mock('#/api/system/user-mfa', () => ({ resetUserMfaApi: vi.fn() }));
vi.mock('#/api/system/dept', () => ({ DEPT_PAGE_SIZE: 100, getDeptListApi: vi.fn() }));
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn(async () => ({ items: {} })),
}));
vi.mock('#/api/system/post', () => ({ getPostListApi: vi.fn() }));
vi.mock('#/api/system/role', () => ({ getRoleListApi: vi.fn() }));
vi.mock('#/api/system/operations', () => ({
  previewExportTaskApi: vi.fn().mockResolvedValue({ total: 5, confirmRequired: false }),
  createExportTaskApi: api.createExport,
}));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true, ready: computed(() => true) }),
}));
vi.mock('#/api/system/deleted-data', () => ({}));
vi.mock('#/components/list-more-filters.vue', () => ({ default: { render: () => null } }));
// 批量操作、详情、编辑弹窗另有测试，这里不渲染。
vi.mock('../batch-actions.vue', () => ({ default: { render: () => null } }));
vi.mock('../detail.vue', () => ({ default: { render: () => null } }));
vi.mock('../edit.vue', () => ({ default: { render: () => null } }));
vi.mock('ant-design-vue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('ant-design-vue')>();
  return { ...actual, message: { ...actual.message, success: api.success } };
});

const EXPORT_CODES = ['system:export:list', 'system:export:create', 'system:user:export'];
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
  const app = createApp({ render: () => h(UserManagement) });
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
  api.codes = [];
  api.list.mockResolvedValue({ items: [], searchableFields: [], total: 0 });
  api.createExport.mockResolvedValue({});
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('user CSV import and async export', () => {
  it('imports users from a CSV file and reloads the list', async () => {
    api.import.mockResolvedValue({ errors: [], failed: 0, imported: 3 });
    const host = await mountPage();
    const input = host.querySelector<HTMLInputElement>('.ant-upload input[type="file"]')!;
    expect(input.accept).toBe('.csv,text/csv');
    const csv = new File(['username\nalice\n'], 'users.csv', { type: 'text/csv' });

    Object.defineProperty(input, 'files', { configurable: true, value: [csv] });
    input.dispatchEvent(new Event('change'));
    await flush();

    expect(api.import).toHaveBeenCalledWith(csv);
    expect(api.success).toHaveBeenCalledWith(
      'system.texts.successfullyImportedArg0Users:{"arg0":3}',
    );
    expect(api.list).toHaveBeenCalledTimes(2);
  });

  // 导出任务要求同时具备创建导出任务和导出用户两个权限，与服务端校验一致。
  it.each([[['system:export:create']], [['system:user:export']]])(
    'explains missing access without both export permissions (%j)',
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

  it('exports the filtered users as a background task', async () => {
    api.codes = EXPORT_CODES;
    const host = await mountPage();
    const username = host.querySelector<HTMLInputElement>('[data-field="username"] input')!;
    username.value = 'alice';
    username.dispatchEvent(new Event('input', { bubbles: true }));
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
      'user',
      expect.objectContaining({ username: 'alice' }),
      false,
    );
    expect(api.push).toHaveBeenCalledWith('/system/export-task');
  });
});
