import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import AttachmentPage from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn(), usage: vi.fn() }));
vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? [key, ...Object.values(params)].join(' ') : key,
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.summary?.(), slots.search?.(), slots.default?.()]);
    },
  },
}));
vi.mock('#/api/system/attachment', () => ({
  beginChunkUploadApi: vi.fn(),
  cancelChunkUploadApi: vi.fn(),
  deleteAttachmentApi: vi.fn(),
  getAttachmentListApi: api.list,
  getAttachmentUsageApi: api.usage,
  signAttachmentUrlApi: vi.fn(),
  getChunkUploadProgressApi: vi.fn(),
  mergeChunkUploadApi: vi.fn(),
  uploadAttachmentApi: vi.fn(),
  uploadChunkApi: vi.fn(),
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
  const app = createApp({ render: () => h(AttachmentPage) });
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

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('attachment storage usage', () => {
  it('shows tenant usage against the package quota', async () => {
    api.list.mockResolvedValue({ items: [], total: 0 });
    api.usage.mockResolvedValue({ fileCount: 3, quotaMb: 10, totalSize: 5 * 1024 * 1024 });
    const host = await mountPage();
    const usage = host.querySelector('[data-attachment-usage]')!;
    expect(usage.textContent).toContain('5.00 MB / 10.00 MB');
    expect(usage.textContent).toContain('3');
    expect(usage.querySelector('.ant-progress')).not.toBeNull();
  });

  it('marks an unlimited quota', async () => {
    api.list.mockResolvedValue({ items: [], total: 0 });
    api.usage.mockResolvedValue({ fileCount: 0, quotaMb: 0, totalSize: 0 });
    const host = await mountPage();
    const usage = host.querySelector('[data-attachment-usage]')!;
    expect(usage.textContent).toContain('system.texts.storageUnlimited');
    expect(usage.querySelector('.ant-progress')).toBeNull();
  });
});
