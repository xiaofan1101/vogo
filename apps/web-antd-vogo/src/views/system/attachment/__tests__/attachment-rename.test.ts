import type { DirectiveBinding, Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { renamedFileName, splitFileName } from '../attachment-rename';
import AttachmentPage from '../index.vue';

const mocks = vi.hoisted(() => ({
  codes: [] as string[],
  download: vi.fn(),
  get: vi.fn(),
  post: vi.fn(),
  save: vi.fn(),
}));
vi.mock('#/api/request', () => ({
  requestClient: { download: mocks.download, get: mocks.get, post: mocks.post },
}));
vi.mock('@vben/utils', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@vben/utils')>()),
  downloadFileFromBlob: mocks.save,
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => mocks.codes.includes(code)),
  }),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
// 页面监听 change 事件；不声明时会落到根元素上，被表格勾选框冒泡的原生 change 触发。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    emits: ['change', 'restored'],
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          slots.search?.(),
          slots.batch?.(),
          slots.extra?.(),
          slots.actions?.(),
          slots.default?.(),
        ]);
    },
  },
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

// 与 v-access:code 的真实行为一致：没有权限码时移除元素。
function removeWithoutCode(element: HTMLElement, binding: DirectiveBinding<string>) {
  if (binding.arg === 'code' && !mocks.codes.includes(binding.value)) element.remove();
}

const file = {
  createdAt: '2026-10-25 10:00:00',
  createdByName: '张三',
  driver: 'local',
  ext: 'pdf',
  mimeType: 'application/pdf',
  size: 1024,
  thumbnailUrl: '',
};
const responses: Record<string, unknown> = {
  '/admin/attachment/list': {
    items: [
      { ...file, id: '2', name: '合同.pdf' },
      { ...file, id: '3', name: '发票.pdf' },
    ],
    total: 2,
  },
  '/admin/attachment/usage': {
    allowedExt: [],
    fileCount: 2,
    maxSizeMb: 100,
    quotaMb: 0,
    totalSize: 2048,
  },
};

async function mountPage() {
  mocks.get.mockImplementation(async (url: string) => responses[url]);
  mocks.post.mockResolvedValue({});
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(AttachmentPage) });
  app.use(Antd);
  app.directive('access', { mounted: removeWithoutCode });
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

function rowOf(name: string) {
  return [...document.querySelectorAll<HTMLElement>('.ant-table-tbody tr.ant-table-row')].find(
    (row) => row.textContent?.includes(name),
  )!;
}

function buttonIn(root: ParentNode, label: string) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (button) => button.textContent?.trim() === label,
  );
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
  mocks.codes = [];
});

describe('attachment rename and batch download', () => {
  it('edits only the name and keeps the extension', () => {
    expect(splitFileName('季度报告.final.PDF')).toEqual({ ext: '.PDF', stem: '季度报告.final' });
    expect(splitFileName('README')).toEqual({ ext: '', stem: 'README' });
    // 与后端一致：以点开头的文件名整体是后缀，例如 .gitignore。
    expect(splitFileName('.gitignore')).toEqual({ ext: '.gitignore', stem: '' });
    expect(renamedFileName('backend', '.gitignore')).toBe('backend.gitignore');
    expect(renamedFileName('  年度总结 ', '.PDF')).toBe('年度总结.PDF');
    expect(renamedFileName('   ', '.pdf')).toBe('');
    expect(renamedFileName('dir/name', '.pdf')).toBe('');
  });

  it('packs the selected files into one zip with a single request', async () => {
    mocks.codes = ['system:attachment:list'];
    const zip = new Blob(['zip']);
    mocks.download.mockResolvedValue(zip);
    await mountPage();
    expect(buttonIn(document, 'system.texts.downloadSelected')!.disabled).toBe(true);

    document.querySelector<HTMLInputElement>('.ant-table-thead .ant-checkbox-input')!.click();
    await flush();
    buttonIn(document, 'system.texts.downloadSelected')!.click();
    await flush();

    expect(mocks.download).toHaveBeenCalledOnce();
    expect(mocks.download).toHaveBeenCalledWith('/admin/attachment/download', {
      params: { ids: ['2', '3'] },
      paramsSerializer: 'brackets',
    });
    expect(mocks.save).toHaveBeenCalledWith({
      fileName: expect.stringMatching(/^files-\d{8}-\d{6}\.zip$/),
      source: zip,
    });
  });

  it('renames a file in place and offers renaming only with its permission', async () => {
    mocks.codes = ['system:attachment:list'];
    await mountPage();
    expect(buttonIn(rowOf('合同.pdf'), 'system.texts.rename')).toBeUndefined();

    cleanup.splice(0).forEach((dispose) => dispose());
    mocks.codes = ['system:attachment:list', 'system:attachment:rename'];
    await mountPage();
    buttonIn(rowOf('合同.pdf'), 'common.more')!.click();
    await flush();
    const rename = [...document.querySelectorAll<HTMLElement>('.ant-dropdown-menu-item')].find(
      (item) => item.textContent?.trim() === 'system.texts.rename',
    );
    rename!.click();
    await flush();
    const dialog = [...document.querySelectorAll<HTMLElement>('.ant-modal')].find(
      (modal) =>
        modal.querySelector('.ant-modal-title')?.textContent?.trim() === 'system.texts.rename',
    )!;
    const input = dialog.querySelector<HTMLInputElement>('input')!;
    expect(input.value).toBe('合同');
    expect(dialog.querySelector('.ant-input-group-addon')?.textContent?.trim()).toBe('.pdf');
    input.value = '采购合同';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    dialog.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();

    expect(mocks.post).toHaveBeenCalledWith('/admin/attachment/rename', {
      id: '2',
      name: '采购合同.pdf',
    });
  });
});
