import type { Slots } from 'vue';

import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import AttachmentPage from '../system/attachment/index.vue';

const api = vi.hoisted(() => ({
  list: vi.fn(),
  references: vi.fn(),
  sign: vi.fn(),
  usage: vi.fn(),
}));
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
  getAttachmentReferencesApi: api.references,
  getAttachmentUsageApi: api.usage,
  signAttachmentUrlApi: api.sign,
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
}

const pdf = {
  createdAt: '2026-10-25 10:00:00',
  createdByName: '张三',
  driver: 'local',
  ext: 'pdf',
  id: '2',
  mimeType: 'application/pdf',
  name: '合同.pdf',
  size: 1024,
  thumbnailUrl: '',
};

function clickAction(name: string) {
  [...document.querySelectorAll<HTMLButtonElement>('.ant-table-tbody button')]
    .find((button) => button.textContent?.trim() === name)!
    .click();
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('attachment actions', () => {
  it('previews inline and downloads with the original name', async () => {
    api.list.mockResolvedValue({ items: [pdf], total: 1 });
    api.usage.mockResolvedValue({
      allowedExt: [],
      fileCount: 1,
      maxSizeMb: 100,
      quotaMb: 0,
      totalSize: 1024,
    });
    api.sign.mockResolvedValue({ expiresAt: 0, url: 'https://files.example.com/x' });
    const open = vi.spyOn(globalThis, 'open').mockReturnValue(null);
    await mountPage();
    expect(document.body.textContent).toContain('张三');

    clickAction('system.texts.preview');
    await flush();
    expect(api.sign).toHaveBeenLastCalledWith('2', 'inline');
    clickAction('system.texts.download');
    await flush();
    expect(api.sign).toHaveBeenLastCalledWith('2', 'attachment');
    expect(open).toHaveBeenCalledTimes(2);
  });

  it('lists where a file is used', async () => {
    api.list.mockResolvedValue({ items: [pdf], total: 1 });
    api.usage.mockResolvedValue({
      allowedExt: [],
      fileCount: 1,
      maxSizeMb: 100,
      quotaMb: 0,
      totalSize: 1024,
    });
    api.references.mockResolvedValue({
      items: [{ column: 'attachment_id', count: 1, recordIds: ['9'], table: 'sys_export_task' }],
    });
    await mountPage();
    clickAction('system.texts.references');
    await flush();
    expect(api.references).toHaveBeenCalledWith('2');
    expect(document.body.textContent).toContain(
      'system.texts.attachmentReferenceTables.sys_export_task',
    );
  });

  // vue-i18n splits message keys on dots, so schema-qualified table names need a dot-free key.
  it('names platform contract and invoice references with resolvable message keys', async () => {
    api.list.mockResolvedValue({ items: [pdf], total: 1 });
    api.usage.mockResolvedValue({
      allowedExt: [],
      fileCount: 1,
      maxSizeMb: 100,
      quotaMb: 0,
      totalSize: 1024,
    });
    api.references.mockResolvedValue({
      items: [
        { column: 'attachment_id', count: 1, recordIds: ['9'], table: 'public.tenant_contract' },
        { column: 'attachment_id', count: 1, recordIds: ['10'], table: 'public.tenant_invoice' },
      ],
    });
    await mountPage();
    clickAction('system.texts.references');
    await flush();
    const text = document.body.textContent ?? '';
    expect(text).toContain('system.texts.attachmentReferenceTables.public_tenant_contract');
    expect(text).toContain('system.texts.attachmentReferenceTables.public_tenant_invoice');
    for (const locale of ['zh-CN', 'en-US']) {
      const messages = JSON.parse(
        readFileSync(
          join(process.cwd(), `apps/web-antd-vogo/src/locales/langs/${locale}/system.json`),
          'utf8',
        ),
      );
      const tables = messages.texts.attachmentReferenceTables;
      expect(tables.public_tenant_contract).toBeTruthy();
      expect(tables.public_tenant_invoice).toBeTruthy();
      expect(Object.keys(tables).some((key) => key.includes('.'))).toBe(false);
    }
  });

  it('searches by uploader and shows which storage config holds each file', async () => {
    api.list.mockResolvedValue({ items: [{ ...pdf, storageConfigName: '本地存储' }], total: 1 });
    api.usage.mockResolvedValue({
      allowedExt: [],
      fileCount: 1,
      maxSizeMb: 10,
      quotaMb: 0,
      totalSize: 1,
    });
    await mountPage();
    expect(document.body.textContent).toContain('本地存储');
    const input = document.querySelector<HTMLInputElement>('[data-field="uploader"] input')!;
    input.value = '张三';
    input.dispatchEvent(new Event('input'));
    await flush();
    [...document.querySelectorAll<HTMLButtonElement>('button')]
      .find((button) => button.textContent?.trim() === 'system.texts.search2')!
      .click();
    await flush();
    expect(api.list).toHaveBeenLastCalledWith(expect.objectContaining({ uploader: '张三' }));
  });
});
