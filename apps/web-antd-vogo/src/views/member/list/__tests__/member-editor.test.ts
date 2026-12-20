import type { MemberApi } from '#/api/member/member';

import { createApp, defineComponent, h, nextTick, reactive } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import MemberEditor from '../components/member-editor.vue';

const state = vi.hoisted(() => ({
  crop: vi.fn(),
  edit: vi.fn(),
  reload: vi.fn(),
  upload: vi.fn(),
  warning: vi.fn(),
}));

vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/member/member', () => ({
  createMemberApi: state.edit,
  updateMemberApi: state.edit,
  uploadMemberAvatarApi: state.upload,
}));
vi.mock('@vben/icons', () => ({ IconifyIcon: () => h('i') }));
vi.mock('@vben/common-ui', () => ({
  VCropper: defineComponent({
    name: 'VCropper',
    setup(_, { expose }) {
      expose({ getCropImage: state.crop });
      return () => h('div', { class: 'member-cropper' });
    },
  }),
}));
vi.mock('ant-design-vue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('ant-design-vue')>();
  return { ...actual, message: { ...actual.message, success: vi.fn(), warning: state.warning } };
});

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function openEditor(record?: Partial<MemberApi.MemberItem>) {
  const host = document.createElement('div');
  document.body.append(host);
  const dialog = reactive<{ open: boolean; record?: MemberApi.MemberItem }>({ open: false });
  const app = createApp(() =>
    h(MemberEditor, {
      groupList: [],
      levelList: [],
      open: dialog.open,
      record: dialog.record,
      reload: state.reload,
      'onUpdate:open': (value: boolean) => (dialog.open = value),
    }),
  );
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  dialog.record = record as MemberApi.MemberItem | undefined;
  dialog.open = true;
  await flush();
  return document.querySelector<HTMLElement>('.ant-drawer')!;
}

function field(modal: HTMLElement, name: string) {
  return modal.querySelector<HTMLInputElement>(`[data-field="${name}"] input`);
}

function formItem(modal: HTMLElement, label: string) {
  return [...modal.querySelectorAll<HTMLElement>('.ant-form-item')].find(
    (item) => item.querySelector('.ant-form-item-label')?.textContent?.trim() === label,
  )!;
}

async function typeInto(input: HTMLInputElement | null, value: string) {
  input!.value = value;
  input!.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

async function save(modal: HTMLElement) {
  modal.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
  await flush();
}

function details(modal: HTMLElement) {
  return Object.fromEntries(
    [...modal.querySelectorAll('.ant-descriptions-item-label')].map((label) => [
      label.textContent?.trim(),
      label.nextElementSibling?.textContent?.trim(),
    ]),
  );
}

async function chooseAvatar(modal: HTMLElement, file: File) {
  const input = modal.querySelector<HTMLInputElement>('.ant-upload input[type="file"]')!;
  Object.defineProperty(input, 'files', { configurable: true, value: [file] });
  input.dispatchEvent(new Event('change'));
  await flush();
}

const existing: Partial<MemberApi.MemberItem> = {
  avatarAttachmentId: '0',
  avatarUrl: '',
  email: 'alice@example.com',
  gender: 0,
  groupId: '0',
  id: '7',
  legalAcceptedAt: '2026-11-01 09:30:00',
  levelId: '0',
  nickname: 'Alice',
  phone: '',
  points: 20,
  privacyVersion: 'privacy-2026.11',
  realName: '',
  registerAt: '2026-11-01 09:29:58',
  registerIp: '203.0.113.9',
  remark: '',
  status: 1,
  termsVersion: 'terms-2026.11',
  userId: 'U202611010001',
  username: 'alice',
};

beforeEach(() => {
  state.edit.mockResolvedValue({});
  URL.createObjectURL = vi.fn(() => 'blob:member-avatar');
  URL.revokeObjectURL = vi.fn();
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('member editor password', () => {
  // 修改已有会员的密码走「重置密码」（单独的权限），编辑表单不再提供密码。
  it('asks for a password only when adding a member', async () => {
    let modal = await openEditor();
    expect(field(modal, 'password')).not.toBeNull();
    await typeInto(field(modal, 'username'), 'bob');
    await save(modal);
    expect(state.warning).toHaveBeenCalledWith('member.list.validateInitialPassword');
    expect(state.edit).not.toHaveBeenCalled();

    await typeInto(field(modal, 'password'), 'Init#2026');
    await save(modal);
    expect(state.edit).toHaveBeenCalledWith(
      expect.objectContaining({ password: 'Init#2026', username: 'bob' }),
    );

    cleanup.splice(0).forEach((dispose) => dispose());
    document.body.innerHTML = '';
    state.edit.mockClear();
    modal = await openEditor(existing);
    expect(field(modal, 'password')).toBeNull();
    await save(modal);
    expect(state.edit).toHaveBeenCalledWith(expect.objectContaining({ id: '7', password: '' }));
  });
});

describe('member info', () => {
  it('shows register time, register ip and agreed legal versions read-only in member details', async () => {
    const modal = await openEditor(existing);

    expect(details(modal)).toMatchObject({
      'member.list.legalAcceptedAt': '2026-11-01 09:30:00',
      'member.list.privacyVersion': 'privacy-2026.11',
      'member.list.registerAt': '2026-11-01 09:29:58',
      'member.list.registerIp': '203.0.113.9',
      'member.list.termsVersion': 'terms-2026.11',
    });
    const inputValues = [...modal.querySelectorAll('input')].map((input) => input.value);
    for (const value of ['terms-2026.11', 'privacy-2026.11', '203.0.113.9']) {
      expect(inputValues).not.toContain(value);
    }

    await save(modal);
    const saved = state.edit.mock.lastCall![0] as Record<string, unknown>;
    for (const key of [
      'legalAcceptedAt',
      'privacyVersion',
      'registerAt',
      'registerIp',
      'termsVersion',
    ]) {
      expect(saved).not.toHaveProperty(key);
    }
  });

  it('leaves the member details out when adding a member', async () => {
    const modal = await openEditor();

    expect(modal.querySelector('.ant-descriptions')).toBeNull();
  });

  // 用户 ID 由租户按规则生成，新建时留空、保存后生成；编辑时只读显示。
  it('generates the user id on save instead of asking for it', async () => {
    let modal = await openEditor();
    let userId = formItem(modal, 'member.list.userId').querySelector('input')!;
    expect(userId.disabled).toBe(true);
    expect(userId.value).toBe('');
    expect(userId.placeholder).toBe('member.list.saveGenerated');

    cleanup.splice(0).forEach((dispose) => dispose());
    document.body.innerHTML = '';
    modal = await openEditor(existing);
    userId = formItem(modal, 'member.list.userId').querySelector('input')!;
    expect(userId.disabled).toBe(true);
    expect(userId.value).toBe('U202611010001');
  });

  it('crops the chosen avatar and uploads it before saving the member', async () => {
    state.crop.mockResolvedValue(new Blob(['png'], { type: 'image/png' }));
    state.upload.mockResolvedValue({ attachmentId: '42', url: 'https://cdn/avatar.png' });
    const modal = await openEditor({
      ...existing,
      avatarAttachmentId: '41',
      avatarUrl: 'https://cdn/old.png',
    });
    const avatar = () => modal.querySelector('.ant-avatar img')?.getAttribute('src');
    expect(avatar()).toBe('https://cdn/old.png');

    await chooseAvatar(modal, new File(['png'], 'photo.png', { type: 'image/png' }));
    expect(document.querySelector('.member-cropper')).not.toBeNull();
    const cropModal = [...document.querySelectorAll<HTMLElement>('.ant-modal')].at(-1)!;
    cropModal.querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
    await flush();
    expect(state.crop).toHaveBeenCalledWith('image/png', 0.92, 'blob', 512, 512);
    expect(avatar()).toBe('blob:member-avatar');
    expect(state.upload).not.toHaveBeenCalled();

    await save(modal);

    const uploaded = state.upload.mock.calls[0]?.[0] as File;
    expect(uploaded).toBeInstanceOf(File);
    expect(uploaded.type).toBe('image/png');
    expect(state.edit).toHaveBeenCalledWith(expect.objectContaining({ avatarAttachmentId: '42' }));
  });

  it('rejects an avatar that is not JPG, PNG or WEBP before cropping', async () => {
    const modal = await openEditor(existing);

    await chooseAvatar(modal, new File(['GIF89a'], 'avatar.gif', { type: 'image/gif' }));

    expect(state.warning).toHaveBeenCalledWith('member.list.avatarTypeInvalid');
    expect(document.querySelector('.member-cropper')).toBeNull();
  });
});
