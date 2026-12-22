import type { Slots } from 'vue';

import type { NoticeApi } from '#/api/notification-center/notice';

import { createApp, h, nextTick } from 'vue';

import Antd, { Modal } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import labels from '../../../locales/langs/zh-CN/notification-center.json';
import Publish from '../publish.vue';

const api = vi.hoisted(() => ({
  codes: new Set<string>(),
  list: vi.fn(),
  previewPublish: vi.fn(),
  previewResend: vi.fn(),
  push: vi.fn(),
  resend: vi.fn(),
  setStatus: vi.fn(),
}));
vi.mock('vue-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-router')>()),
  useRouter: () => ({ push: api.push }),
}));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.has(code)),
  }),
}));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('#/locales', () => ({
  $t: (key: string, params: Record<string, unknown> = {}) => {
    if (key === 'core.list.separator') return '、';
    const text = labels[key.replace('notification-center.', '') as keyof typeof labels] ?? key;
    return text.replaceAll(/\{(\w+)\}/g, (_, name: string) => String(params[name]));
  },
}));
vi.mock('#/composables/use-field-access', () => ({
  useFieldAccess: () => ({ canEdit: () => true, canView: () => true }),
}));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup(_: unknown, { slots }: { slots: Slots }) {
      return () => h('main', [slots.default?.()]);
    },
  },
}));
vi.mock('#/api/notification-center/notice', () => ({
  deleteNoticeApi: vi.fn(),
  getNoticeListApi: api.list,
  previewNoticePublishApi: api.previewPublish,
  previewNoticeResendApi: api.previewResend,
  resendNoticeApi: api.resend,
  setNoticeStatusApi: api.setStatus,
}));
vi.mock('../notice-edit.vue', () => ({ default: { render: () => null } }));

const ALL_CODES = [
  'system:notice:status',
  'notification:send',
  'notification:delivery:list',
  'system:notice:edit',
];

function notice(patch: Partial<NoticeApi.Item>): NoticeApi.Item {
  return {
    content: '内容',
    deliveryCounts: {},
    deliverySettings: { channels: ['inbox', 'email'], smsVariables: {} },
    id: '1',
    publishedAt: '',
    readCount: 0,
    recipientCount: 0,
    remark: '',
    status: 2,
    targetIds: [],
    targetType: 'all',
    title: '停机维护',
    type: 1,
    ...patch,
  } as NoticeApi.Item;
}
const published = {
  deliveryCounts: { failed: 2, queued: 0, sent: 7 },
  publishedAt: '2026-12-20T02:00:00Z',
  readCount: 4,
  recipientCount: 9,
  status: 1,
};

const cleanup: (() => void)[] = [];
async function flush() {
  for (let i = 0; i < 6; i++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
async function mountWith(item: NoticeApi.Item) {
  api.list.mockResolvedValue({ items: [item], total: 1 });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(Publish);
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => app.unmount());
  await flush();
  return host;
}
function button(text: string) {
  return [...document.querySelectorAll<HTMLButtonElement>('button')].find(
    (node) => node.textContent?.replaceAll(/\s/g, '') === text.replaceAll(/\s/g, ''),
  );
}
const statusSwitch = () => document.querySelector<HTMLButtonElement>('button[role="switch"]')!;
// 刚取消的确认框还在播放关闭动画时仍留在页面上，取最后打开的那一个。
const confirmBox = () => [...document.querySelectorAll('.ant-modal-confirm')].at(-1);
const confirmText = () => confirmBox()?.textContent ?? '';
async function answer(selector: string) {
  confirmBox()!.querySelector<HTMLButtonElement>(`.ant-modal-confirm-btns ${selector}`)!.click();
  await flush();
}

beforeEach(() => {
  api.codes = new Set(ALL_CODES);
  api.setStatus.mockResolvedValue({});
  api.resend.mockResolvedValue({ sendCount: 3 });
});
afterEach(() => {
  Modal.destroyAll();
  cleanup.splice(0).forEach((fn) => fn());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('notice publishing list', () => {
  it('disables the status switch without the status permission', async () => {
    api.codes.delete('system:notice:status');
    await mountWith(notice({}));
    expect(statusSwitch().disabled).toBe(true);
    statusSwitch().click();
    await flush();
    expect(api.previewPublish).not.toHaveBeenCalled();
    expect(api.setStatus).not.toHaveBeenCalled();
  });

  it('shows who will receive a draft before enabling it for the first time', async () => {
    api.previewPublish.mockResolvedValue({
      recipientCount: 120,
      channels: [
        { channel: 'sms', sendCount: 118, skippedCount: 0, targets: [], unreachableCount: 2 },
        {
          channel: 'feishu',
          sendCount: 122,
          skippedCount: 0,
          targets: ['运维群', '值班群'],
          unreachableCount: 0,
        },
      ],
    });
    await mountWith(notice({}));
    statusSwitch().click();
    await flush();
    expect(api.previewPublish).toHaveBeenCalledWith({ id: '1' });
    for (const text of [
      '停机维护',
      '站内消息：120 人',
      '短信：118 条',
      '2 人没有可用的手机号',
      '飞书：运维群、值班群、私信 120 人',
    ]) {
      expect(confirmText()).toContain(text);
    }
    await answer('.ant-btn:not(.ant-btn-primary)');
    expect(api.setStatus).not.toHaveBeenCalled();

    statusSwitch().click();
    await flush();
    await answer('.ant-btn-primary');
    expect(api.setStatus).toHaveBeenCalledWith(['1'], 1);
    expect(api.list).toHaveBeenCalledTimes(2);
  });

  it('keeps the actions of a notice saved without delivery settings', async () => {
    await mountWith(notice({ ...published, deliverySettings: { channels: null } as never }));
    expect(button('system.texts.delete')).toBeDefined();
    expect(button('补发')).toBeUndefined();
  });

  it('re-enables a published notice directly because it is not sent again', async () => {
    await mountWith(notice({ ...published, status: 2 }));
    statusSwitch().click();
    await flush();
    expect(api.previewPublish).not.toHaveBeenCalled();
    expect(api.setStatus).toHaveBeenCalledWith(['1'], 1);
  });

  it('opens the delivery records of the notice from a delivery count', async () => {
    const host = await mountWith(notice(published));
    expect(host.textContent).toContain('已提交渠道 7');
    expect(host.textContent).not.toContain('等待发送');
    button('发送失败2')!.click();
    expect(api.push).toHaveBeenCalledWith({
      path: '/notification-center/deliveries/notifications',
      query: { noticeId: '1', status: 'failed' },
    });
  });

  it('hides delivery counts without the delivery permission', async () => {
    api.codes.delete('notification:delivery:list');
    const host = await mountWith(notice({ ...published, deliveryCounts: null }));
    expect(host.textContent).not.toContain('外部渠道投递');
    expect(host.textContent).toContain('已读人数');
  });

  it('resends only after confirming how many messages go out', async () => {
    api.previewResend.mockResolvedValue({
      recipientCount: 9,
      channels: [
        { channel: 'email', sendCount: 3, skippedCount: 7, targets: [], unreachableCount: 0 },
      ],
    });
    await mountWith(notice(published));
    button('补发')!.click();
    await flush();
    expect(api.previewResend).toHaveBeenCalledWith('1');
    expect(confirmText()).toContain('当前接收人：9 人');
    expect(confirmText()).toContain('邮件：3 条');
    expect(confirmText()).toContain('7 条已发送、排队中或待确认，不再发送');
    expect(api.resend).not.toHaveBeenCalled();
    await answer('.ant-btn-primary');
    expect(api.resend).toHaveBeenCalledWith('1');
  });

  it('does not ask to confirm a resend that would send nothing', async () => {
    api.previewResend.mockResolvedValue({
      recipientCount: 9,
      channels: [
        { channel: 'email', sendCount: 0, skippedCount: 9, targets: [], unreachableCount: 0 },
      ],
    });
    await mountWith(notice(published));
    button('补发')!.click();
    await flush();
    expect(confirmText()).toBe('');
    expect(api.resend).not.toHaveBeenCalled();
  });

  it.each([
    ['a draft', {}, ALL_CODES],
    [
      'an inbox-only notice',
      { ...published, deliverySettings: { channels: ['inbox'], smsVariables: {} } },
      ALL_CODES,
    ],
    ['a sender without the status permission', published, ['notification:send']],
    ['a publisher without the send permission', published, ['system:notice:status']],
  ])('offers no resend for %s', async (_, patch, codes) => {
    api.codes = new Set(codes);
    await mountWith(notice(patch as Partial<NoticeApi.Item>));
    expect(button('补发')).toBeUndefined();
  });
});
