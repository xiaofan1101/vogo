import type { Slots } from 'vue';

import type { CronApi } from '#/api/system/cron';

import { createApp, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import CronLogDrawer from '../log-drawer.vue';

const api = vi.hoisted(() => ({ confirm: vi.fn(), list: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/components/list-page-toolbar.vue', () => ({
  default: {
    setup:
      (_: unknown, { slots }: { slots: Slots }) =>
      () =>
        h('div', slots.default?.()),
  },
}));
vi.mock('#/components/table-batch-actions.vue', () => ({ default: { render: () => h('span') } }));
vi.mock('#/api/system/cron', () => ({
  confirmCronLogApi: api.confirm,
  getCronLogApi: api.list,
  getCronLogDetailApi: vi.fn(),
  retryCronLogApi: vi.fn(),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('system task log confirmation', () => {
  it('records the checked result of an unknown run', async () => {
    api.list.mockResolvedValue({
      items: [
        {
          confirmRemark: '',
          confirmedAt: '',
          confirmedBy: '0',
          createdAt: '',
          duration: 0,
          error: '结果未知',
          finishedAt: '',
          id: '9',
          invokeTarget: 'cleanExpiredLogs',
          retryOf: '0',
          startedAt: '',
          status: 5,
          taskId: '1',
          taskName: '清理日志',
          tenantId: 'default',
          triggerKind: 'scheduled',
        },
      ],
      total: 1,
    });
    api.confirm.mockResolvedValue({});
    const host = document.createElement('div');
    document.body.append(host);
    const open = ref(false);
    const task = { id: '1', name: '清理日志' } as CronApi.Item;
    const app = createApp({
      render: () =>
        h(CronLogDrawer, {
          'onUpdate:open': (value: boolean) => (open.value = value),
          open: open.value,
          task,
        }),
    });
    app.use(Antd);
    app.directive('access', {});
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    open.value = true;
    await flush();

    [...document.querySelectorAll<HTMLButtonElement>('.ant-table-tbody button')]
      .find((button) => button.textContent?.trim() === 'system.texts.confirmResult')!
      .click();
    await flush();
    const remark = document.querySelector<HTMLTextAreaElement>('[data-test="confirm-remark"]')!;
    remark.value = '外部系统已核对';
    remark.dispatchEvent(new Event('input'));
    await flush();
    [...document.querySelectorAll<HTMLButtonElement>('.ant-modal-footer button')].at(-1)!.click();
    await flush();
    expect(api.confirm).toHaveBeenCalledWith({
      ids: ['9'],
      remark: '外部系统已核对',
      result: 'failed',
    });
  });
});
