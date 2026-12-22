import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import SmsTemplate from '../sms-template.vue';

const api = vi.hoisted(() => ({ list: vi.fn(), preview: vi.fn(), send: vi.fn() }));

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
}));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/api/notification-center/sms', () => ({
  createSmsTemplateApi: vi.fn(),
  deleteSmsTemplateApi: vi.fn(),
  getSmsTemplateListApi: api.list,
  previewSmsApi: api.preview,
  sendSmsApi: api.send,
  setSmsTemplateStatusApi: vi.fn(),
  updateSmsTemplateApi: vi.fn(),
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup:
      (_: unknown, { slots }: { slots: Slots }) =>
      () =>
        h('main', slots.default?.()),
  },
}));
// 每一行只留下操作按钮，点「预览并发送」打开弹窗。
vi.mock('#/components/table-row-actions.vue', () => ({
  default: {
    props: ['items'],
    setup: (props: { items: { key: string; run: () => void }[] }) => () =>
      props.items.map((item) => h('button', { 'data-action': item.key, onClick: item.run })),
  },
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
  const app = createApp({ render: () => h(SmsTemplate) });
  app.use(Antd);
  app.directive('access', {});
  // 请求失败由请求层提示，这里收下页面继续抛出的错误。
  app.config.errorHandler = () => {};
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

async function openDialog(row = 0) {
  document.querySelectorAll<HTMLButtonElement>('[data-action="prepareSend"]')[row]!.click();
  await flush();
}

const dialog = () => document.querySelector<HTMLElement>('.ant-modal')!;
const inputs = () => [...dialog().querySelectorAll<HTMLInputElement>('input.ant-input')];

async function fill(index: number, value: string) {
  const input = inputs()[index]!;
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

async function clickSend() {
  dialog().querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn-primary')!.click();
  await flush();
}

async function closeDialog() {
  dialog()
    .querySelector<HTMLButtonElement>('.ant-modal-footer .ant-btn:not(.ant-btn-primary)')!
    .click();
  await flush();
}

const requestIds = () => api.send.mock.calls.map((call) => call[1] as string);

const notices = {
  error: vi.spyOn(message, 'error'),
  success: vi.spyOn(message, 'success'),
  warning: vi.spyOn(message, 'warning'),
};

beforeEach(() => {
  const template = { code: 'notice', content: '', name: '通知', status: 1 };
  api.list.mockResolvedValue({
    items: [
      { ...template, id: '1' },
      { ...template, id: '2' },
    ],
    total: 2,
  });
  api.preview.mockResolvedValue({ content: '固定内容', variables: [] });
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.clearAllMocks();
});

describe('sending an SMS by hand', () => {
  it('sends again with a new request id after a definite failure', async () => {
    await mountPage();
    await openDialog();
    await fill(0, '13800138000');

    api.send.mockResolvedValueOnce({ logId: '1', status: 'failed' });
    await clickSend();
    api.send.mockResolvedValueOnce({ logId: '2', status: 'failed' });
    await clickSend();
    api.send.mockResolvedValueOnce({ logId: '3', status: 'sent' });
    await clickSend();

    expect(new Set(requestIds()).size).toBe(3);
    expect(notices.error.mock.calls).toEqual([
      ['operations.sms.sendFailed'],
      ['operations.sms.sendFailed'],
    ]);
    expect(notices.success).toHaveBeenCalledTimes(1);
  });

  it('keeps the request id when the result never arrived, also after reopening the dialog', async () => {
    await mountPage();
    await openDialog();
    await fill(0, '13800138000');

    api.send.mockRejectedValueOnce(new Error('Network Error'));
    await clickSend();
    await closeDialog();
    await openDialog();
    await fill(0, '13800138000');
    api.send.mockResolvedValueOnce({ logId: '1', status: 'sent' });
    await clickSend();

    expect(requestIds()).toHaveLength(2);
    expect(new Set(requestIds()).size).toBe(1);
  });

  it('uses a new request id once the phone number changes', async () => {
    await mountPage();
    await openDialog();
    await fill(0, '13800138000');
    api.send.mockRejectedValueOnce(new Error('Network Error'));
    await clickSend();

    await fill(0, '13900139000');
    api.send.mockResolvedValueOnce({ logId: '1', status: 'sent' });
    await clickSend();

    expect(new Set(requestIds()).size).toBe(2);
  });

  it('warns about an unconfirmed result and does not send it again from the same dialog', async () => {
    await mountPage();
    await openDialog();
    await fill(0, '13800138000');

    api.send.mockResolvedValue({ logId: '1', status: 'unknown' });
    await clickSend();
    await clickSend();

    expect(new Set(requestIds()).size).toBe(1);
    expect(notices.warning).toHaveBeenCalledWith(
      expect.stringContaining('operations.sms.sendUnconfirmed'),
    );
    expect(notices.success).not.toHaveBeenCalled();

    // 已经提示过待确认，关掉再打开重发是核对后的主动操作，算一次新的发送。
    await closeDialog();
    await openDialog();
    await fill(0, '13800138000');
    api.send.mockResolvedValueOnce({ logId: '2', status: 'sent' });
    await clickSend();
    expect(new Set(requestIds()).size).toBe(2);
  });

  it('sends once when the button is clicked repeatedly', async () => {
    await mountPage();
    await openDialog();
    await fill(0, '13800138000');
    let finish: (value: unknown) => void = () => {};
    api.send.mockReturnValueOnce(new Promise((resolve) => (finish = resolve)));

    await clickSend();
    await clickSend();
    expect(api.send).toHaveBeenCalledTimes(1);

    finish({ logId: '1', status: 'sent' });
    await flush();
    expect(notices.success).toHaveBeenCalledTimes(1);
  });

  it('says that the phone number is missing', async () => {
    await mountPage();
    await openDialog();
    await clickSend();

    expect(api.send).not.toHaveBeenCalled();
    expect(dialog().textContent).toContain('operations.sms.phoneRequired');
  });

  it('asks for each template variable instead of JSON', async () => {
    api.preview.mockResolvedValue({
      content: '[name] 您好，订单 [amount] 元',
      variables: ['name', 'amount'],
    });
    await mountPage();
    await openDialog();

    expect(dialog().querySelector('textarea')).toBeNull();
    expect([...dialog().querySelectorAll('label')].map((label) => label.textContent)).toEqual([
      'operations.sms.phone',
      'name',
      'amount',
    ]);

    await fill(0, '13800138000');
    await fill(1, '张三');
    await clickSend();
    expect(api.send).not.toHaveBeenCalled();
    expect(dialog().textContent).toContain('operations.sms.variableRequired:{"name":"amount"}');

    await fill(2, '20');
    api.send.mockResolvedValueOnce({ logId: '1', status: 'sent' });
    await clickSend();
    expect(api.send).toHaveBeenCalledWith('1', expect.any(String), '13800138000', {
      amount: '20',
      name: '张三',
    });
  });

  it('previews with the values filled in so far', async () => {
    api.preview.mockResolvedValue({ content: '[name] [amount]', variables: ['name', 'amount'] });
    await mountPage();
    await openDialog();
    await fill(1, '张三');

    [...dialog().querySelectorAll('button')]
      .find((button) => button.textContent?.includes('operations.common.preview'))!
      .click();
    await flush();

    // 没填的变量不传，由后端在预览里显示成 [变量名]。
    expect(api.preview).toHaveBeenLastCalledWith('1', { name: '张三' });
  });

  it('shows only the phone number for a template without variables', async () => {
    await mountPage();
    await openDialog();
    expect(inputs()).toHaveLength(1);
  });

  it('ignores the variables of a template that is no longer open', async () => {
    let finishFirst: (value: unknown) => void = () => {};
    api.preview.mockReturnValueOnce(new Promise((resolve) => (finishFirst = resolve)));
    await mountPage();
    await openDialog(0);
    await closeDialog();
    api.preview.mockResolvedValueOnce({ content: '[code]', variables: ['code'] });
    await openDialog(1);

    finishFirst({ content: '[name]', variables: ['name'] });
    await flush();

    expect([...dialog().querySelectorAll('label')].map((label) => label.textContent)).toEqual([
      'operations.sms.phone',
      'code',
    ]);
  });
});
