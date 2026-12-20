import { createApp, h, nextTick } from 'vue';

import { setCurrentTimezone } from '@vben/utils';

import Antd from 'ant-design-vue';
import dayjs from 'dayjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { setupDatePickerTimezone } from '#/adapter/date-picker-timezone';

import OperLogPage from '../index.vue';

const api = vi.hoisted(() => ({
  createExport: vi.fn(),
  list: vi.fn(),
  modules: vi.fn(),
  push: vi.fn(),
}));
// 应用里 ant-design-vue 用的是 es 版；vitest 加载的是 CommonJS 版（lib），选择器读的是 lib 里那份 dayjs 配置。
vi.mock(
  'ant-design-vue/es/vc-picker/generate/dayjs',
  () => import('ant-design-vue/lib/vc-picker/generate/dayjs'),
);
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('vue-router', () => ({ useRouter: () => ({ push: api.push }) }));
vi.mock('#/api/system/deleted-data', () => ({}));
vi.mock('#/api/system/oper-log', () => ({
  getOperLogListApi: api.list,
  getOperLogModulesApi: api.modules,
}));
vi.mock('#/api/system/operations', () => ({
  previewExportTaskApi: vi.fn().mockResolvedValue({ total: 5, confirmRequired: false }),
  createExportTaskApi: api.createExport,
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
  const app = createApp({ render: () => h(OperLogPage) });
  app.use(Antd);
  // 与 bootstrap 一致：选择器按界面时区。
  setupDatePickerTimezone();
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function moduleSelect() {
  return document.querySelector<HTMLElement>('[data-test="oper-log-module-filter"]')!;
}

async function openModules() {
  moduleSelect()
    .querySelector<HTMLElement>('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
}

async function typeModule(text: string) {
  const input = moduleSelect().querySelector<HTMLInputElement>('input')!;
  input.value = text;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

function visibleOptions() {
  return [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')].map((option) =>
    option.textContent?.trim(),
  );
}

async function clickButton(text: string) {
  const button = [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.trim() === text,
  )!;
  button.click();
  await flush();
}

beforeEach(() => {
  api.list.mockResolvedValue({ items: [], total: 0 });
  api.modules.mockResolvedValue({
    items: [
      { label: '用户管理', value: 'user' },
      { label: '角色管理', value: 'role' },
      { label: '已删除数据', value: 'deleted-data' },
    ],
  });
  api.createExport.mockResolvedValue({});
});
afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('operation log module filter', () => {
  it('lists every module by name and narrows the list as the user types', async () => {
    await mountPage();
    await openModules();

    expect(visibleOptions()).toEqual(['用户管理', '角色管理', '已删除数据']);

    await typeModule('角色');

    expect(visibleOptions()).toEqual(['角色管理']);
  });

  it('searches by the object a request changed', async () => {
    await mountPage();
    const input = document.querySelector<HTMLInputElement>(
      '[data-test="oper-log-target-filter"] input, input[data-test="oper-log-target-filter"]',
    )!;
    input.value = ' acme ';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();

    await clickButton('common.search');

    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ target: 'acme' }));
  });

  it('searches and exports by the chosen module, and reset clears it', async () => {
    await mountPage();
    await openModules();
    await typeModule('角色');
    document.querySelector<HTMLElement>('.ant-select-item-option')!.click();
    await flush();

    await clickButton('common.search');
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ module: 'role', page: 1 }));

    await clickButton('operations.common.export');
    await vi.waitFor(() => {
      const filtered = [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')].find(
        (x) => x.textContent?.includes('operations.common.exportFiltered'),
      );
      expect(filtered).toBeDefined();
      filtered!.click();
    });
    await vi.waitFor(() => expect(api.createExport).toHaveBeenCalled());
    expect(api.createExport).toHaveBeenCalledWith(
      'oper_log',
      expect.objectContaining({ module: 'role' }),
      false,
    );

    await clickButton('common.reset');
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ module: undefined }));
  });

  it('still lists logs when the module list cannot be loaded', async () => {
    api.modules.mockRejectedValue(new Error('network'));
    await mountPage();

    expect(api.list).toHaveBeenCalledTimes(1);
    await openModules();
    expect(visibleOptions()).toEqual([]);
  });
});

function logItem(overrides: Record<string, unknown>) {
  return {
    changeDetail: '',
    targetIds: [],
    targetType: '',
    traceId: 'trace-1',
    createdAt: '2026-12-06 17:16:33',
    duration: 123,
    id: '1',
    ip: '127.0.0.1',
    method: 'POST',
    requestBody: '{"id":"9"}',
    responseBody: '{"code":0}',
    status: 1,
    title: '角色管理 - 权限变更',
    url: '/api/v1/admin/role/permissions/update',
    userAgent: 'Mozilla/5.0',
    userId: '1',
    username: 'admin',
    ...overrides,
  };
}

async function openDetail() {
  await clickButton('system.texts.details');
  return document.querySelector<HTMLElement>('.ant-modal')!;
}

function descriptionValue(container: HTMLElement, label: string) {
  const cell = [...container.querySelectorAll('.ant-descriptions-item-label')].find(
    (item) => item.textContent?.trim() === label,
  );
  return cell?.nextElementSibling?.textContent?.trim() ?? '';
}

describe('operation log details', () => {
  it('shows the states before and after the change, formatted for reading', async () => {
    api.list.mockResolvedValue({
      items: [
        logItem({ changeDetail: '{"before":{"grants":["a"]},"after":{"grants":["a","b"]}}' }),
      ],
      total: 1,
    });
    await mountPage();

    const modal = await openDetail();

    expect(modal.textContent).toContain('system.texts.changeDetail');
    expect(modal.querySelector('[data-test="oper-log-change-detail"]')?.textContent).toBe(
      JSON.stringify({ before: { grants: ['a'] }, after: { grants: ['a', 'b'] } }, null, 2),
    );
  });

  it('names the objects the request changed and its trace id', async () => {
    api.list.mockResolvedValue({
      items: [logItem({ targetIds: ['acme', 'globex'], targetType: '租户' })],
      total: 1,
    });
    await mountPage();

    const modal = await openDetail();

    expect(modal.querySelector('[data-test="oper-log-target"]')?.textContent?.trim()).toBe(
      'core.text.labelValue:{"label":"租户","value":"acme, globex"}',
    );
    expect(modal.textContent).toContain('trace-1');
  });

  it('shows the operation time in local time instead of the raw UTC value', async () => {
    const createdAt = '2026-12-09T03:30:47Z';
    api.list.mockResolvedValue({ items: [logItem({ createdAt })], total: 1 });
    await mountPage();

    const modal = await openDetail();

    expect(descriptionValue(modal, 'system.texts.operationTime')).toBe(
      dayjs(createdAt).format('YYYY-MM-DD HH:mm:ss'),
    );
  });

  it('leaves the section out when the request recorded no change', async () => {
    api.list.mockResolvedValue({ items: [logItem({})], total: 1 });
    await mountPage();

    const modal = await openDetail();

    expect(modal.textContent).not.toContain('system.texts.changeDetail');
  });
});

function timeRangeInputs() {
  const field = [...document.querySelectorAll<HTMLElement>('.ant-form-item')].find(
    (item) =>
      item.querySelector('.ant-form-item-label')?.textContent?.trim() ===
      'system.texts.operationTime',
  )!;
  return [...field.querySelectorAll<HTMLInputElement>('.ant-picker-input input')];
}

async function openTimeRange() {
  timeRangeInputs()[0]!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
}

describe('operation log time range', () => {
  afterEach(() => {
    vi.useRealTimers();
    setCurrentTimezone();
  });

  it('takes today from the interface time zone and sends its instants', async () => {
    // 界面时区可在偏好设置里改，和浏览器时区不同；选一个几乎不会是本机时区的。
    setCurrentTimezone('Pacific/Kiritimati');
    vi.useFakeTimers({ toFake: ['Date'] });
    // 此刻在 Kiritimati（UTC+14）已是 9 月 8 日 00:15:30，在 UTC 和东八区仍是 9 月 7 日。
    vi.setSystemTime(new Date('2026-09-07T10:15:30Z'));
    await mountPage();

    await openTimeRange();
    await clickButton('core.datePicker.today');

    expect(timeRangeInputs().map((input) => input.value)).toEqual([
      '2026-09-08 00:00:00',
      '2026-09-08 23:59:59',
    ]);
    await clickButton('common.search');
    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({
        beginTime: '2026-09-07T10:00:00.000Z',
        endTime: '2026-09-08T09:59:59.999999Z',
      }),
    );
  });

  it('reads hand-picked days in the interface time zone', async () => {
    setCurrentTimezone('Pacific/Kiritimati');
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-09-07T10:15:30Z'));
    await mountPage();

    await openTimeRange();
    for (const date of ['2026-09-01', '2026-09-03']) {
      document
        .querySelector<HTMLElement>(`.ant-picker-cell[title="${date}"] .ant-picker-cell-inner`)!
        .click();
      await flush();
      document.querySelector<HTMLButtonElement>('.ant-picker-ok button')!.click();
      await flush();
    }

    expect(timeRangeInputs().map((input) => input.value)).toEqual([
      '2026-09-01 00:00:00',
      '2026-09-03 23:59:59',
    ]);
    await clickButton('common.search');
    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({
        beginTime: '2026-08-31T10:00:00.000Z',
        endTime: '2026-09-03T09:59:59.999999Z',
      }),
    );
  });

  it('searches the whole of today from the today shortcut', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 8, 7, 10, 15, 30));
    await mountPage();

    await openTimeRange();
    await clickButton('core.datePicker.today');
    await clickButton('common.search');

    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({
        beginTime: new Date(2026, 8, 7).toISOString(),
        endTime: new Date(2026, 8, 7, 23, 59, 59).toISOString().replace('.000Z', '.999999Z'),
      }),
    );
  });

  it('searches through the end of the last picked day when dates are picked by hand', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 8, 7, 10, 15, 30));
    await mountPage();

    await openTimeRange();
    for (const date of ['2026-09-01', '2026-09-03']) {
      document
        .querySelector<HTMLElement>(`.ant-picker-cell[title="${date}"] .ant-picker-cell-inner`)!
        .click();
      await flush();
      document.querySelector<HTMLButtonElement>('.ant-picker-ok button')!.click();
      await flush();
    }
    await clickButton('common.search');

    expect(api.list).toHaveBeenLastCalledWith(
      expect.objectContaining({
        beginTime: new Date(2026, 8, 1).toISOString(),
        endTime: new Date(2026, 8, 3, 23, 59, 59).toISOString().replace('.000Z', '.999999Z'),
      }),
    );
  });
});
