import { createApp, defineComponent, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

import AvatarUpload from '../avatar-upload.vue';

const state = vi.hoisted(() => ({
  crop: vi.fn(),
  upload: vi.fn(),
  warning: vi.fn(),
}));

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/system/user', () => ({ uploadUserAvatarApi: state.upload }));
vi.mock('@vben/icons', () => ({ IconifyIcon: defineComponent({ render: () => h('i') }) }));
vi.mock('@vben/common-ui', () => ({
  VCropper: defineComponent({
    name: 'VCropper',
    setup(_, { expose }) {
      expose({ getCropImage: state.crop });
      return () => h('div', { class: 'cropper' });
    },
  }),
}));
vi.mock('ant-design-vue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('ant-design-vue')>();
  return { ...actual, message: { ...actual.message, error: vi.fn(), warning: state.warning } };
});

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

function mount(onUploaded: (result: unknown) => void) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(AvatarUpload, { fallback: 'A', onUploaded }) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
}

async function choose(file: File) {
  const input = document.querySelector<HTMLInputElement>('[data-test="avatar-upload-input"]')!;
  Object.defineProperty(input, 'files', { configurable: true, value: [file] });
  input.dispatchEvent(new Event('change'));
  await flush();
}

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('avatar upload', () => {
  it('rejects files that are not JPG, PNG or WEBP, or larger than 2MB, before cropping', async () => {
    mount(vi.fn());
    await choose(new File(['GIF89a'], 'avatar.gif', { type: 'image/gif' }));
    await choose(
      new File([new Uint8Array(2 * 1024 * 1024 + 1)], 'avatar.png', { type: 'image/png' }),
    );

    expect(state.warning).toHaveBeenCalledTimes(2);
    expect(document.querySelector('.cropper')).toBeNull();
    expect(state.upload).not.toHaveBeenCalled();
  });

  it('uploads the cropped square image and hands the attachment to the page', async () => {
    URL.createObjectURL = vi.fn(() => 'blob:avatar');
    URL.revokeObjectURL = vi.fn();
    state.crop.mockResolvedValue(new Blob(['png'], { type: 'image/png' }));
    state.upload.mockResolvedValue({
      attachmentId: '42',
      expiresAt: 1,
      url: 'https://cdn/avatar.png',
    });
    const uploaded = vi.fn();
    mount(uploaded);

    await choose(new File(['png'], 'photo.png', { type: 'image/png' }));
    expect(document.querySelector('.cropper')).not.toBeNull();
    document.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();

    expect(state.crop).toHaveBeenCalledWith('image/png', 0.92, 'blob', 512, 512);
    expect(state.upload.mock.calls[0]?.[0]).toBeInstanceOf(File);
    expect(uploaded).toHaveBeenCalledWith({
      attachmentId: '42',
      expiresAt: 1,
      url: 'https://cdn/avatar.png',
    });
  });
});
