import { createApp, h, nextTick, ref } from 'vue';

import Antd, { ConfigProvider, message } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import AttachmentCell from '../attachment-cell.vue';
import AttachmentUpload from '../attachment-upload.vue';
import ColorInput from '../color-input.vue';
import ReferenceCascader from '../reference-cascader.vue';
import ReferenceSelect from '../reference-select.vue';

const api = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('#/api/request', () => ({ requestClient: api }));
vi.mock('#/locales', () => ({
  $t: (key: string, args?: Record<string, string>) =>
    key === 'core.list.separator' ? ', ' : [key, ...Object.values(args ?? {})].join(' '),
}));

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 4; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function mount(render: () => ReturnType<typeof h>) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  return host;
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  vi.restoreAllMocks();
  vi.resetAllMocks();
});

const firstId = '9007199254740993';
const secondId = '9007199254740995';

function page(id: string, name: string) {
  return { items: [{ fields: { code: 'HQ', name }, id }] };
}

function mouseDown(selector: string) {
  document
    .querySelector<HTMLElement>(selector)!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
}

function inputText(selector: string, text: string) {
  const input = document.querySelector<HTMLInputElement>(selector)!;
  input.value = text;
  input.dispatchEvent(new Event('input', { bubbles: true }));
}

describe('reference select', () => {
  it('keeps the current table label when an older lookup finishes, and clears the scalar ID', async () => {
    const old = Promise.withResolvers<ReturnType<typeof page>>();
    api.get.mockReturnValueOnce(old.promise).mockResolvedValueOnce(page(firstId, 'Current'));
    const value = ref<string | string[] | undefined>(firstId);
    const table = ref('old_table');
    const host = mount(() =>
      h(ReferenceSelect, {
        'onUpdate:value': (next) => (value.value = next),
        table: table.value,
        value: value.value,
      }),
    );
    table.value = 'new_table';
    await flush();
    old.resolve(page(firstId, 'Stale'));
    await flush();
    expect(api.get).toHaveBeenLastCalledWith('/admin/reference/options', {
      params: { ids: [firstId], table: 'new_table' },
      paramsSerializer: 'brackets',
    });
    expect(host.textContent).toContain('HQ, Current');
    expect(host.textContent).not.toContain('Stale');
    mouseDown('.ant-select-clear');
    await flush();
    expect(value.value).toBeUndefined();
    expect(host.textContent).not.toContain('HQ, Current');
  });

  it('splits lookup batches without truncating selected IDs', async () => {
    const ids = Array.from({ length: 101 }, (_, i) => String(i + 1));
    api.get.mockResolvedValueOnce(page('1', 'First')).mockResolvedValueOnce(page('101', 'Last'));
    const host = mount(() => h(ReferenceSelect, { mode: 'multiple', table: 'dept', value: ids }));
    await flush();
    expect(api.get.mock.calls.map(([, config]) => config.params.ids)).toEqual([
      ids.slice(0, 100),
      ids.slice(100),
    ]);
    expect(host.textContent).toContain('HQ, First');
    expect(host.textContent).toContain('HQ, Last');
  });

  it('ignores delayed results during debounce and retains precise, ordered multi-value IDs', async () => {
    const stale = Promise.withResolvers<ReturnType<typeof page>>();
    api.get
      .mockResolvedValueOnce(page(firstId, 'Initial'))
      .mockReturnValueOnce(stale.promise)
      .mockResolvedValueOnce(page(secondId, 'Fresh'));
    const value = ref<string | string[] | undefined>([firstId]);
    const host = mount(() =>
      h(ReferenceSelect, {
        mode: 'multiple',
        'onUpdate:value': (next) => (value.value = next),
        table: 'dept',
        value: value.value,
      }),
    );
    await flush();
    mouseDown('.ant-select-selector');
    await flush();
    inputText('.ant-select-selection-search-input', 'a'.repeat(65));
    await flush();
    stale.resolve(page('2', 'Stale'));
    await flush();
    expect(document.body.textContent).not.toContain('Stale');
    await vi.waitFor(() => expect(document.body.textContent).toContain('Fresh'));
    expect(api.get.mock.lastCall?.[1].params).toEqual({ keyword: 'a'.repeat(64), table: 'dept' });
    document.querySelector<HTMLElement>('.ant-select-item-option')!.click();
    await flush();
    expect(value.value).toEqual([firstId, secondId]);
    expect(host.textContent).toContain('HQ, Initial');
    expect(host.textContent).toContain('HQ, Fresh');
    mouseDown('.ant-select-clear');
    await flush();
    expect(value.value).toEqual([]);
  });

  it('loads roots and direct children on demand, then marks the empty node as a leaf', async () => {
    api.get
      .mockResolvedValueOnce(page(firstId, 'Root'))
      .mockResolvedValueOnce(page(secondId, 'Branch'))
      .mockResolvedValueOnce({ items: [] });
    const value = ref<string | string[] | undefined>();
    mount(() =>
      h(ReferenceSelect, {
        'onUpdate:value': (next) => (value.value = next),
        table: 'dept',
        tree: true,
        value: value.value,
      }),
    );
    mouseDown('.ant-select-selector');
    await flush();
    expect(api.get.mock.lastCall?.[1].params).toEqual({ pid: '0', table: 'dept' });
    document.querySelector<HTMLElement>('.ant-select-tree-switcher')!.click();
    await flush();
    expect(api.get.mock.lastCall?.[1].params).toEqual({ pid: firstId, table: 'dept' });
    expect(document.body.textContent).toContain('HQ, Branch');
    document.querySelectorAll<HTMLElement>('.ant-select-tree-switcher')[1]!.click();
    await flush();
    expect(api.get.mock.lastCall?.[1].params).toEqual({ pid: secondId, table: 'dept' });
    expect(document.querySelector('.ant-select-tree-switcher-noop')).toBeTruthy();
    document.querySelectorAll<HTMLElement>('.ant-select-tree-title')[1]!.click();
    await flush();
    expect(value.value).toBe(secondId);
  });
});

describe('reference cascader', () => {
  it.each(['0', firstId])(
    'can select sibling 51 under %s without submitting the pagination entry',
    async (pid) => {
      const root = Array.from({ length: 50 }, (_, i) => page(String(i + 1), `Root${i}`).items[0]!);
      api.get.mockImplementation(async (_url, { params }) => {
        if (params.pid === pid) return params.afterId ? page('51', 'Last') : { items: root };
        if (params.pid === '0') return page(firstId, 'Parent');
        return { items: [] };
      });
      const update = vi.fn();
      mount(() => h(ReferenceCascader, { table: 'dept', 'onUpdate:value': update }));
      mouseDown('.ant-select-selector');
      await flush();
      if (pid !== '0') {
        document.querySelector<HTMLElement>('.ant-cascader-menu-item')!.click();
        await flush();
        update.mockClear();
      }
      const entries = () =>
        [...document.querySelectorAll('.ant-cascader-menu')]
          .at(-1)!
          .querySelectorAll<HTMLElement>('.ant-cascader-menu-item');
      entries()[50]!.click();
      await flush();
      expect(update).not.toHaveBeenCalled();
      expect(api.get.mock.lastCall?.[1].params).toMatchObject({ pid, afterId: '50' });
      expect(entries()[50]!.textContent).toContain('Last');
      entries()[50]!.click();
      await flush();
      expect(update).toHaveBeenCalledWith('51');
    },
  );

  it('loads the root and a second level, emits just the final ID and clears it', async () => {
    const parent = page(firstId, 'Root').items[0]!;
    const child = page(secondId, 'Branch').items[0]!;
    api.get.mockImplementation(async (_url, { params }) => {
      if (params.pid === '0') return { items: [parent] };
      if (params.pid === firstId) return { items: [child] };
      if (params.pid === secondId) return { items: [] };
      if (params.ids?.[0] === firstId) return { items: [{ ...parent, path: [parent] }] };
      return { items: [{ ...child, path: [parent, child] }] };
    });
    const value = ref<string>();
    const host = mount(() =>
      h(ReferenceCascader, {
        'onUpdate:value': (next) => (value.value = next),
        table: 'dept',
        value: value.value,
      }),
    );
    expect(api.get).not.toHaveBeenCalled();
    mouseDown('.ant-select-selector');
    await flush();
    expect(api.get.mock.lastCall?.[1].params).toEqual({ pid: '0', table: 'dept' });
    document.querySelector<HTMLElement>('.ant-cascader-menu-item')!.click();
    await flush();
    expect(api.get.mock.calls.some(([, req]) => req.params.pid === firstId)).toBe(true);
    document.querySelectorAll<HTMLElement>('.ant-cascader-menu-item')[1]!.click();
    await flush();
    expect(value.value).toBe(secondId);
    expect(host.textContent).toContain('HQ, Root / HQ, Branch');
    mouseDown('.ant-select-clear');
    await flush();
    expect(value.value).toBeUndefined();
  });

  it('does not overwrite a path when an older detail lookup arrives late', async () => {
    const stale = Promise.withResolvers<ReturnType<typeof page>>();
    api.get.mockReturnValueOnce(stale.promise).mockResolvedValueOnce(page(secondId, 'New'));
    const value = ref(firstId);
    const host = mount(() => h(ReferenceCascader, { table: 'dept', value: value.value }));
    value.value = secondId;
    await flush();
    expect(api.get.mock.lastCall?.[1].params).toEqual({
      ids: [secondId],
      includePath: true,
      table: 'dept',
    });
    stale.resolve(page(firstId, 'Old'));
    await flush();
    expect(host.textContent).toContain('HQ, New');
    expect(host.textContent).not.toContain('Old');
  });
});

function chooseFiles(...files: File[]) {
  const input = document.querySelector<HTMLInputElement>('input[type=file]')!;
  Object.defineProperty(input, 'files', { configurable: true, value: files });
  input.dispatchEvent(new Event('change', { bubbles: true }));
}

function imageFile(name = 'photo.png') {
  return new File(['PNG'], name, { type: 'image/png' });
}

describe('attachment fields', () => {
  it('shows a preview or a filename link plus the total, and never links a script URL', async () => {
    const local = '/api/v1/attachment/download?token=sample';
    const host = mount(() =>
      h('div', [
        h(AttachmentCell, { count: 4, kind: 'image', name: 'photo.png', url: local }),
        h(AttachmentCell, {
          count: 2,
          kind: 'file',
          name: 'spec.pdf',
          url: 'https://storage.test/spec',
        }),
        h(AttachmentCell, { kind: 'file', name: 'unsafe', url: 'javascript:alert(1)' }),
      ]),
    );
    await flush();
    expect(host.querySelector('img')?.getAttribute('src')).toBe(local);
    expect(host.querySelectorAll('a')).toHaveLength(1);
    expect(host.querySelector('a')?.href).toBe('https://storage.test/spec');
    expect(host.querySelector('a')?.textContent).toBe('spec.pdf');
    expect([...host.querySelectorAll('.ant-tag')].map((tag) => tag.textContent)).toEqual([
      '4',
      '2',
    ]);
  });

  it('uploads a single image as multipart data, signs it inline and clears its ID', async () => {
    const pending = Promise.withResolvers<{ id: string }>();
    api.post.mockReturnValueOnce(pending.promise);
    api.get.mockResolvedValueOnce({ url: '/preview' });
    const value = ref<string | string[] | undefined>('');
    const host = mount(() =>
      h(AttachmentUpload, {
        kind: 'image',
        'onUpdate:value': (next) => (value.value = next),
        value: value.value,
      }),
    );
    expect(host.querySelector('input')?.accept).toBe('image/*');
    chooseFiles(imageFile());
    await flush();
    expect(host.textContent).toContain('system.texts.largeUploadUploading');
    expect(api.post.mock.calls[0]?.[0]).toBe('/admin/attachment/upload');
    expect(api.post.mock.calls[0]?.[1].get('file').name).toBe('photo.png');
    pending.resolve({ id: firstId });
    await flush();
    expect(value.value).toBe(firstId);
    expect(api.get).toHaveBeenCalledWith('/admin/attachment/sign-url', {
      params: { disposition: 'inline', id: firstId },
    });
    expect(host.querySelector('img')?.getAttribute('src')).toBe('/preview');
    expect(host.querySelector('img')?.alt).toBe('photo.png');
    host.querySelector('button')!.click();
    await flush();
    expect(value.value).toBe('');
    expect(host.querySelector('img')).toBeNull();
  });

  it('keeps existing IDs when one upload fails and only appends successful files in order', async () => {
    api.get.mockResolvedValue({ url: '/file' });
    api.post
      .mockResolvedValueOnce({ id: secondId })
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ id: '7' });
    const value = ref<string | string[] | undefined>([firstId]);
    const host = mount(() =>
      h(AttachmentUpload, {
        accept: '.png',
        kind: 'file',
        multiple: true,
        'onUpdate:value': (next) => (value.value = next),
        value: value.value,
      }),
    );
    await flush();
    expect(host.querySelector('a')?.textContent).toContain(firstId);
    expect(api.get.mock.calls[0]?.[1].params).toEqual({ disposition: 'attachment', id: firstId });
    chooseFiles(imageFile('first.png'), imageFile('bad.png'), imageFile('last.png'));
    await flush();
    expect(value.value).toEqual([firstId, secondId, '7']);
    expect(host.querySelector('[role=alert]')?.textContent).toContain('bad.png');
    expect(host.textContent).toContain('last.png');
    host.querySelectorAll('button')[1]!.click();
    await flush();
    expect(value.value).toEqual([firstId, '7']);
  });

  it('clears a previous batch failure when the same field is reused for another record', async () => {
    api.get.mockResolvedValue({ url: '/file' });
    api.post.mockResolvedValueOnce({ id: secondId }).mockRejectedValueOnce(new Error('offline'));
    const value = ref<string | string[] | undefined>([firstId]);
    const host = mount(() =>
      h(AttachmentUpload, {
        kind: 'file',
        multiple: true,
        'onUpdate:value': (next) => (value.value = next),
        value: value.value,
      }),
    );
    chooseFiles(imageFile('ok.png'), imageFile('bad.png'));
    await flush();
    expect(host.querySelector('[role=alert]')?.textContent).toContain('bad.png');
    value.value = ['17'];
    await flush();
    expect(host.querySelector('[role=alert]')).toBeNull();
    expect(host.textContent).not.toContain('ok.png');
    expect(host.textContent).toContain('17');
  });

  it('checks the configured file type and the hard cap before uploading', async () => {
    const warning = vi.spyOn(message, 'warning').mockImplementation(vi.fn());
    mount(() => h(AttachmentUpload, { accept: '.jpg', kind: 'image', limit: 30, multiple: true }));
    chooseFiles(imageFile());
    await flush();
    expect(warning).toHaveBeenCalledWith('system.texts.fileTypeNotAllowedArg0 photo.png');
    chooseFiles(...Array.from({ length: 21 }, (_, i) => imageFile(`photo${i}.jpg`)));
    await flush();
    expect(warning).toHaveBeenCalledWith('core.attachmentUpload.limit 20');
    expect(api.post).not.toHaveBeenCalled();
  });

  it('discards stale signatures and uploads when the form switches records', async () => {
    const sign = Promise.withResolvers<{ url: string }>();
    const pending = Promise.withResolvers<{ id: string }>();
    api.get.mockReturnValueOnce(sign.promise).mockResolvedValueOnce({ url: '/new' });
    api.post.mockReturnValueOnce(pending.promise);
    const value = ref<string | string[] | undefined>([firstId]);
    const host = mount(() =>
      h(AttachmentUpload, {
        kind: 'image',
        multiple: true,
        'onUpdate:value': (next) => (value.value = next),
        value: value.value,
      }),
    );
    chooseFiles(imageFile('old.png'));
    await flush();
    value.value = [secondId];
    await flush();
    sign.resolve({ url: '/old' });
    pending.resolve({ id: '7' });
    await flush();
    expect(host.querySelector('img')?.getAttribute('src')).toBe('/new');
    expect(value.value).toEqual([secondId]);
  });
});

describe('color input', () => {
  it('validates editable hex text and updates both ways, including a cleared optional field', async () => {
    const value = ref<string | undefined>('#123abc');
    const host = mount(() =>
      h(ColorInput, {
        'onUpdate:value': (next) => (value.value = next),
        value: value.value,
      }),
    );
    expect(host.querySelector<HTMLInputElement>('input[type=color]')?.value).toBe('#123abc');
    inputText('input[type=text]', '#12345G');
    await flush();
    expect(host.querySelector('[role=alert]')?.textContent).toBe('core.colorInput.invalid');
    inputText('input[type=text]', '#abCD12');
    await flush();
    expect(host.querySelector('[role=alert]')).toBeNull();
    expect(value.value).toBe('#abCD12');
    inputText('input[type=color]', '#123456');
    await flush();
    expect(host.querySelector<HTMLInputElement>('input[type=text]')?.value).toBe('#123456');
    inputText('input[type=text]', '');
    await flush();
    expect(value.value).toBe('');
    expect(host.querySelector('[role=alert]')).toBeNull();
  });

  it('honors the read-only form context for native inputs and uploads', async () => {
    const changed = vi.fn();
    const host = mount(() =>
      h(ConfigProvider, { componentDisabled: true }, () => [
        h(ColorInput, { 'onUpdate:value': changed, value: '#124567' }),
        h(AttachmentUpload, { kind: 'image', 'onUpdate:value': changed }),
      ]),
    );
    expect(host.querySelector<HTMLInputElement>('input[type=color]')?.disabled).toBe(true);
    expect(host.querySelector('button')?.disabled).toBe(true);
    inputText('input[type=color]', '#123456');
    await flush();
    expect(changed).not.toHaveBeenCalled();
    expect(api.post).not.toHaveBeenCalled();
  });
});
