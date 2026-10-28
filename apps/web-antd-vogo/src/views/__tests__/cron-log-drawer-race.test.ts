import type { CronApi } from '#/api/system/cron';

import { createApp, defineComponent, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import CronLogDrawer from '../system/cron/log-drawer.vue';

const api = vi.hoisted(() => ({ logs: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/api/system/cron', () => ({
  clearCronLogApi: vi.fn(),
  confirmCronLogApi: vi.fn(),
  getCronHandlersApi: vi.fn().mockResolvedValue({ items: [] }),
  getCronLogApi: api.logs,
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

function logOf(task: string) {
  return { error: `error-from-${task}`, id: task, status: 2, taskId: task, taskName: task };
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('cron log drawer', () => {
  it('shows the logs of the task that is open now even if an earlier request answers later', async () => {
    let answerFirst: (value: unknown) => void = () => {};
    api.logs
      .mockImplementationOnce(() => new Promise((resolve) => (answerFirst = resolve)))
      .mockResolvedValueOnce({ items: [logOf('B')], total: 1 });
    const task = ref({ id: 'A', name: 'A' } as CronApi.Item);
    const open = ref(false);
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp(
      defineComponent({
        setup: () => () => h(CronLogDrawer, { open: open.value, task: task.value }),
      }),
    );
    app.use(Antd);
    app.directive('access', {});
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    await flush();
    open.value = true;
    await flush();
    task.value = { id: 'B', name: 'B' } as CronApi.Item;
    await flush();
    answerFirst({ items: [logOf('A')], total: 1 });
    await flush();
    const text = document.body.textContent ?? '';
    expect(text).toContain('error-from-B');
    expect(text).not.toContain('error-from-A');
  });

  it('checks dictionary item fields against the dictionary item resource', async () => {
    const { readFileSync } = await import('node:fs');
    const { fileURLToPath } = await import('node:url');
    const read = (path: string) =>
      readFileSync(fileURLToPath(new URL(path, import.meta.url)), 'utf8');
    expect(read('../system/dict/data.vue')).toContain("useFieldAccess('system:dict-data')");
  });
});
