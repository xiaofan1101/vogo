import type { NoticeApi } from '#/api/notification-center/notice';

import { createApp, h, nextTick, ref } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import NoticeEdit from '../notice-edit.vue';

const api = vi.hoisted(() => ({
  codes: new Set<string>(),
  create: vi.fn(),
  preview: vi.fn(),
  roles: vi.fn(),
  update: vi.fn(),
  users: vi.fn(),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.has(code)),
  }),
}));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/api/system/user', () => ({ getUserListApi: api.users }));
vi.mock('#/api/system/role', () => ({ getRoleListApi: api.roles }));
vi.mock('#/components/dept-tree-select.vue', () => ({
  default: { render: () => h('div', { 'data-test': 'dept-select' }) },
}));
vi.mock('#/api/notification-center/notice', () => ({
  createNoticeApi: api.create,
  previewNoticePublishApi: api.preview,
  updateNoticeApi: api.update,
}));
vi.mock('#/api/notification-center', () => ({
  getMessageTemplatesApi: vi.fn(),
  getNotificationChannelOptionsApi: vi.fn(),
  getNotificationTemplatesApi: vi.fn(),
}));
vi.mock('#/views/notification-center/template-preview.vue', () => ({
  default: { render: () => null },
}));

const cleanup: (() => void)[] = [];
async function flush() {
  for (let i = 0; i < 8; i++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
async function open(record?: Partial<NoticeApi.Item>) {
  const host = document.createElement('div');
  document.body.append(host);
  const shown = ref(false);
  const app = createApp({ render: () => h(NoticeEdit, { open: shown.value, record } as never) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => app.unmount());
  shown.value = true;
  await flush();
}
const footer = () =>
  [...document.querySelectorAll<HTMLButtonElement>('.ant-drawer-footer button')].map((node) =>
    node.textContent?.trim(),
  );
async function click(text: string) {
  [...document.querySelectorAll<HTMLButtonElement>('button')]
    .find((node) => node.textContent?.trim() === text)!
    .click();
  await flush();
}
async function chooseScope(text: string) {
  [...document.querySelectorAll<HTMLElement>('.ant-segmented-item')]
    .find((node) => node.textContent?.trim() === text)!
    .querySelector('input')!
    .click();
  await flush();
}
const draft = {
  content: '内容',
  id: '7',
  publishedAt: '',
  remark: '',
  status: 2,
  targetIds: [],
  targetType: 'all' as const,
  title: '停机维护',
  type: 1,
};

beforeEach(() => {
  api.codes = new Set(['system:notice:status', 'system:role:list', 'system:user:list']);
  api.preview.mockResolvedValue({ channels: [], recipientCount: 12 });
  api.update.mockResolvedValue({});
  api.users.mockResolvedValue({ items: [], searchableFields: [], total: 0 });
  api.roles.mockResolvedValue({ items: [{ id: '5', name: '客服' }], total: 1 });
});
afterEach(() => {
  Modal.destroyAll();
  cleanup.splice(0).forEach((fn) => fn());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('notice editor actions', () => {
  it('saves a draft without asking and publishes only after confirmation', async () => {
    await open(draft);
    expect(footer()).toEqual([
      'common.cancel',
      'notification-center.saveDraft',
      'notification-center.publish',
    ]);
    await click('notification-center.publish');
    expect(api.preview).toHaveBeenCalledWith({ id: '7', targetIds: [], targetType: 'all' });
    expect(document.querySelector('[data-test="notice-send-preview"]')).not.toBeNull();
    expect(api.update).not.toHaveBeenCalled();
    document.querySelector<HTMLButtonElement>('.ant-modal-confirm-btns .ant-btn-primary')!.click();
    await flush();
    expect(api.update).toHaveBeenCalledWith(expect.objectContaining({ id: '7', status: 1 }));
  });

  it('keeps the draft unpublished when saved as a draft', async () => {
    await open(draft);
    await click('notification-center.saveDraft');
    expect(api.preview).not.toHaveBeenCalled();
    expect(api.update).toHaveBeenCalledWith(expect.objectContaining({ id: '7', status: 2 }));
  });

  it('only offers saving a draft without the status permission', async () => {
    api.codes.delete('system:notice:status');
    await open(draft);
    expect(footer()).toEqual(['common.cancel', 'notification-center.saveDraft']);
    await click('notification-center.saveDraft');
    expect(api.update).toHaveBeenCalledWith(expect.objectContaining({ status: 2 }));
  });

  it('saves a published notice in place without publishing it again', async () => {
    await open({ ...draft, publishedAt: '2026-12-20T02:00:00Z', status: 1 });
    expect(footer()).toEqual(['common.cancel', 'system.texts.save']);
    await click('system.texts.save');
    expect(api.preview).not.toHaveBeenCalled();
    expect(api.update).toHaveBeenCalledWith(expect.objectContaining({ status: 1 }));
  });

  it('clears the selection when the recipient scope changes and requires a new one', async () => {
    await open({ ...draft, targetIds: ['90071992547409931'], targetType: 'users' });
    await chooseScope('listFilter.selectedRoles');
    expect(api.roles).toHaveBeenCalledWith(expect.objectContaining({ page: 1, status: 1 }));
    await click('notification-center.saveDraft');
    expect(api.update).not.toHaveBeenCalled();
    await chooseScope('listFilter.allUsers');
    await click('notification-center.saveDraft');
    expect(api.update).toHaveBeenCalledWith(
      expect.objectContaining({ targetIds: [], targetType: 'all' }),
    );
  });

  it('does not let a scope be chosen when its options cannot be listed', async () => {
    await open(draft);
    const depts = [...document.querySelectorAll('.ant-segmented-item')].find((node) =>
      node.textContent?.includes('listFilter.selectedDepts'),
    );
    expect(depts?.classList.contains('ant-segmented-item-disabled')).toBe(true);
  });
});
