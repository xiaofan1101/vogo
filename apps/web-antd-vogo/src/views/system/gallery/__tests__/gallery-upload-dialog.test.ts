import type { GalleryApi } from '#/api/system/gallery';

import { createApp, h, nextTick, ref } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import GalleryImageEdit from '../edit.vue';

const api = vi.hoisted(() => ({ create: vi.fn(), update: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/system/gallery', () => ({
  createGalleryImageApi: api.create,
  updateGalleryImageApi: api.update,
}));

const MB = 1024 * 1024;
const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 8; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountDialog(record?: GalleryApi.Item) {
  const host = document.createElement('div');
  document.body.append(host);
  const open = ref(false);
  const onSuccess = vi.fn();
  const app = createApp({
    render: () =>
      h(GalleryImageEdit, {
        onSuccess,
        open: open.value,
        record,
        'onUpdate:open': (value: boolean) => (open.value = value),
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
  return { onSuccess, open };
}

function imageFile(name: string, size: number) {
  const file = new File(['x'], name, { type: 'image/png' });
  Object.defineProperty(file, 'size', { value: size });
  return file;
}

async function pick(file: File) {
  const input = document.querySelector<HTMLInputElement>('.ant-modal input[type="file"]')!;
  Object.defineProperty(input, 'files', { configurable: true, value: [file] });
  input.dispatchEvent(new Event('change', { bubbles: true }));
  await flush();
}

function nameInput() {
  return document.querySelector<HTMLInputElement>(
    '.ant-modal input[placeholder="gallery.enterImageName"]',
  )!;
}

async function confirm() {
  document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('gallery upload dialog', () => {
  it('rejects an image over 50 MB before anything is uploaded', async () => {
    const error = vi.spyOn(message, 'error').mockImplementation(() => (() => {}) as never);
    await mountDialog();

    await pick(imageFile('huge.png', 50 * MB + 1));
    await confirm();

    expect(error).toHaveBeenCalledWith('gallery.fileTooLarge');
    expect(nameInput().value).toBe('');
    expect(api.create).not.toHaveBeenCalled();
  });

  it('prefills the name from the file and uploads it with the form values', async () => {
    api.create.mockResolvedValue({ id: '5' });
    const { onSuccess, open } = await mountDialog();

    const file = imageFile('Sunset beach.webp', 2 * MB);
    await pick(file);
    expect(nameInput().value).toBe('Sunset beach');

    await confirm();

    expect(api.create).toHaveBeenCalledWith({
      file,
      name: 'Sunset beach',
      sort: undefined,
      status: 1,
    });
    expect(onSuccess).toHaveBeenCalledTimes(1);
    expect(open.value).toBe(false);
  });

  it('edits an existing image without asking for a file', async () => {
    api.update.mockResolvedValue({});
    await mountDialog({
      createdAt: '',
      createdBy: '',
      createdByName: '',
      editable: true,
      expiresAt: 0,
      id: '3',
      name: 'Forest',
      sort: 4,
      source: 'tenant',
      status: 2,
      updatedAt: '',
      updatedBy: '',
      updatedByName: '',
      url: '',
    });

    expect(document.querySelector('.ant-modal input[type="file"]')).toBeNull();
    await confirm();

    expect(api.update).toHaveBeenCalledWith({ id: '3', name: 'Forest', sort: 4, status: 2 });
  });
});
