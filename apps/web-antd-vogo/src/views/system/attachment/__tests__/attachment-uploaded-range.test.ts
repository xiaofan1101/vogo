import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import AttachmentPage from '../index.vue';

const api = vi.hoisted(() => ({ list: vi.fn(), usage: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.search?.(), slots.default?.()]);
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

const HISTORY_SHORTCUTS = [
  'core.datePicker.today',
  'core.datePicker.yesterday',
  'core.datePicker.last7Days',
  'core.datePicker.last30Days',
  'core.datePicker.last90Days',
  'core.datePicker.thisWeek',
  'core.datePicker.thisMonth',
  'core.datePicker.lastMonth',
];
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

function dropdownButton(label: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('.ant-picker-dropdown button')].find(
    (button) => button.textContent?.trim() === label,
  );
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe('attachment upload time filter', () => {
  it('offers the history shortcuts and searches whole days from the chosen one', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 8, 7, 15, 30));
    api.list.mockResolvedValue({ items: [], total: 0 });
    api.usage.mockResolvedValue({ fileCount: 0, quotaMb: 0, totalSize: 0 });
    const host = await mountPage();

    host
      .querySelector<HTMLInputElement>('[data-field="uploadedAt"] .ant-picker input')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    expect(document.querySelector('.ant-picker-dropdown .ant-picker-panel')).not.toBeNull();
    expect(
      [...document.querySelectorAll('.ant-picker-dropdown button')].map((button) =>
        button.textContent?.trim(),
      ),
    ).toEqual(expect.arrayContaining(HISTORY_SHORTCUTS));

    dropdownButton('core.datePicker.today')!.click();
    await flush();
    [...host.querySelectorAll<HTMLButtonElement>('button')]
      .find((button) => button.textContent?.trim() === 'system.texts.search2')!
      .click();
    await flush();

    const params = api.list.mock.calls.at(-1)![0];
    expect(new Date(params.createdFrom)).toEqual(new Date(2026, 8, 7));
    expect(new Date(params.createdTo)).toEqual(new Date(2026, 8, 8));
    expect(params.createdTo).toMatch(/[+-]\d{2}:\d{2}$|Z$/);
  });
});
