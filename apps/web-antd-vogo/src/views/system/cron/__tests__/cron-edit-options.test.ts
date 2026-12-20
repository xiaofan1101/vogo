import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import CronEdit from '../edit.vue';

const api = vi.hoisted(() => ({ edit: vi.fn(), handlers: vi.fn(), preview: vi.fn() }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? [key, ...Object.values(params)].join(' ') : key,
}));
vi.mock('#/api/system/cron', () => ({
  createCronApi: api.edit,
  updateCronApi: api.edit,
  getCronHandlersApi: api.handlers,
  previewCronApi: api.preview,
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountEdit(record?: Record<string, unknown>) {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const app = createApp({
    render: () =>
      h(CronEdit, {
        'onUpdate:open': (value: boolean) => (open.value = value),
        open: open.value,
        record: record as never,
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

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('system task editing', () => {
  it('offers registered handlers and previews the schedule', async () => {
    api.handlers.mockResolvedValue({ items: ['cleanExpiredLogs', 'export_task_process'] });
    api.preview.mockResolvedValue({
      times: ['2026-10-26 02:00:00', '2026-10-27 02:00:00'],
      valid: true,
    });
    await mountEdit({
      concurrent: false,
      cronExpression: '0 0 2 * * *',
      groupName: 'default',
      id: '1',
      invokeTarget: 'cleanExpiredLogs',
      misfirePolicy: 1,
      name: '清理日志',
      remark: '',
      sort: 0,
      status: 1,
    });
    expect(api.handlers).toHaveBeenCalled();
    expect(api.preview).toHaveBeenCalledWith('0 0 2 * * *');
    expect(document.body.textContent).toContain('2026-10-27 02:00:00');
    expect(document.body.textContent).toContain('system.texts.cronHandlers.cleanExpiredLogs');
  });

  it('explains why there is no handler to choose instead of an empty list', async () => {
    api.handlers.mockResolvedValue({ items: [] });
    api.preview.mockResolvedValue({ times: [], valid: true });
    await mountEdit();
    const target = [...document.querySelectorAll<HTMLElement>('.ant-form-item')].find(
      (item) =>
        item.querySelector('label')?.textContent?.trim() === 'system.texts.invocationTarget',
    )!;
    target
      .querySelector('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const dropdown = [...document.querySelectorAll('.ant-select-dropdown')].at(-1)!;
    expect(dropdown.textContent?.trim()).toBe('system.texts.noCronHandlers');
  });

  it('fills the expression from the generator', async () => {
    api.handlers.mockResolvedValue({ items: ['cleanExpiredLogs'] });
    api.preview.mockResolvedValue({ times: [], valid: true });
    await mountEdit();
    document.querySelector<HTMLButtonElement>('[data-test="cron-generator-toggle"]')!.click();
    await flush();
    document.querySelector<HTMLButtonElement>('[data-test="cron-generator-apply"]')!.click();
    await flush();
    expect(api.preview).toHaveBeenLastCalledWith('0 0 2 * * *');
  });

  it('marks an incomplete expression inside the form instead of failing the request', async () => {
    api.handlers.mockResolvedValue({ items: ['cleanExpiredLogs'] });
    api.preview.mockResolvedValue({ times: [], valid: false });
    await mountEdit({
      concurrent: false,
      cronExpression: '0 */15',
      groupName: 'default',
      id: '1',
      invokeTarget: 'cleanExpiredLogs',
      misfirePolicy: 1,
      name: '清理日志',
      remark: '',
      sort: 0,
      status: 1,
    });
    expect(document.body.textContent).toContain('system.texts.cronExpressionInvalid');
  });
});
