import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import QueuePage from '../system/queue/index.vue';

const api = vi.hoisted(() => ({ list: vi.fn(), overview: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/system/operations', () => ({
  cancelQueueItemApi: vi.fn(),
  getQueueListApi: api.list,
  getQueueOverviewApi: api.overview,
  retryQueueItemApi: vi.fn(),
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

describe('system queue page', () => {
  it('opens the first queue the user can see', async () => {
    api.overview.mockResolvedValue({
      items: [
        {
          failed: 0,
          name: '附件删除',
          pending: 0,
          processing: 0,
          queue: 'attachment_delete',
          total: 0,
        },
      ],
    });
    api.list.mockResolvedValue({ items: [], total: 0 });
    const host = document.createElement('div');
    document.body.append(host);
    const app = createApp({ render: () => h(QueuePage) });
    app.use(Antd);
    app.directive('access', {});
    app.mount(host);
    cleanup.push(() => {
      app.unmount();
      host.remove();
    });
    await flush();
    expect(api.list).toHaveBeenCalledTimes(1);
    expect(api.list).toHaveBeenCalledWith(expect.objectContaining({ queue: 'attachment_delete' }));
  });
});
