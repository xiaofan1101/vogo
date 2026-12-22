import type { Component, Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import labels from '../../../locales/langs/zh-CN/notification-center.json';
import Inbox from '../../_core/inbox/index.vue';
import Channels from '../channels.vue';
import Templates from '../templates.vue';

const api = vi.hoisted(() => ({
  inbox: vi.fn(),
  detail: vi.fn(),
  read: vi.fn(),
  batch: vi.fn(),
  dismiss: vi.fn(),
  changed: vi.fn(),
  channels: vi.fn(),
  save: vi.fn(),
  saveBot: vi.fn(),
  simulate: vi.fn(),
  templates: vi.fn(),
  preview: vi.fn(),
  manage: true,
}));
// 外框只负责标题和布局，这里换成只渲染标题、说明和各插槽的替身，不拉起回收站接口和路由。
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    props: ['description', 'title'],
    setup(props: { description?: string; title?: string }, { slots }: { slots: Slots }) {
      return () =>
        h('main', [
          h('h1', props.title),
          props.description ? h('p', props.description) : null,
          slots.search?.(),
          slots.batch?.(),
          slots.extra?.(),
          slots.actions?.(),
          slots.default?.(),
        ]);
    },
  },
}));
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }), useRouter: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => api.manage }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('@vben/preferences', () => ({ preferences: { app: { locale: 'zh-CN' } } }));
vi.mock('#/locales', () => ({
  $t: (key: string) =>
    labels[key.replace('notification-center.', '') as keyof typeof labels] || key,
}));
vi.mock('#/api/notification-center/notice', () => ({
  getInboxApi: api.inbox,
  getInboxDetailApi: api.detail,
  markInboxReadApi: api.read,
  markInboxReadBatchApi: api.batch,
  notifyInboxChanged: api.changed,
  clearInboxApi: vi.fn(),
  dismissInboxItemApi: api.dismiss,
  markAllInboxReadApi: vi.fn(),
}));
vi.mock('#/api/notification-center', () => ({
  getNotificationChannelsApi: api.channels,
  updateNotificationChannelApi: api.save,
  simulateNotificationApi: api.simulate,
  getMessageTemplatesApi: api.templates,
  previewMessageTemplateApi: api.preview,
  createMessageTemplateApi: vi.fn(),
  updateMessageTemplateApi: vi.fn(),
  notificationChannels: [
    'inbox',
    'email',
    'sms',
    'feishu',
    'lark',
    'wecom',
    'dingtalk',
    'telegram',
    'webhook',
  ],
  smsProviders: ['http', 'aliyun', 'tencent'],
}));
vi.mock('#/api/bot', () => ({
  botPlatforms: ['feishu', 'lark', 'wecom', 'dingtalk', 'telegram'],
  updateNotificationBotChannelApi: api.saveBot,
}));
vi.mock('#/components/user-select.vue', () => ({ default: { render: () => null } }));
vi.mock('#/api/system/identity-source', () => ({
  getIdentitySourcesApi: vi.fn(async () => ({ items: [], total: 0 })),
}));
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn(async () => ({ items: {} })),
}));
const cleanup: (() => void)[] = [];
async function flush() {
  for (let i = 0; i < 3; i++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
async function mount(component: Component) {
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(component) });
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return host;
}
function button(host: ParentNode, text: string) {
  const result = [...host.querySelectorAll<HTMLButtonElement>('button')].find((node) =>
    node.textContent?.replaceAll(' ', '').includes(text),
  );
  expect(result, `button ${text}`).toBeDefined();
  return result!;
}
const item = {
  id: '9007199254740999',
  noticeId: '9007199254740998',
  title: '任务失败通知',
  content: '需要检查的任务',
  sourceKind: 'task',
  isRead: false,
  createdAt: '2026-09-08 12:13:14',
};
beforeEach(() => {
  vi.clearAllMocks();
  api.manage = true;
  api.inbox.mockResolvedValue({ items: [{ ...item }], total: 1, unreadCount: 1 });
  api.detail.mockResolvedValue({ item: { ...item } });
  api.read.mockResolvedValue({});
  api.batch.mockResolvedValue({});
  api.channels.mockResolvedValue({
    items: [
      {
        channel: 'email',
        status: 1,
        host: 'smtp.example.invalid',
        port: 587,
        from: 'notice@example.invalid',
        username: 'fixture',
        tlsMode: 'starttls',
        hasSecret: true,
      },
    ],
  });
  api.save.mockResolvedValue({});
});
afterEach(() => {
  cleanup.splice(0).forEach((close) => close());
  document.body.innerHTML = '';
});

const botChannels = ['feishu', 'lark', 'wecom', 'dingtalk', 'telegram'];
function botView(platform: string, saved = false) {
  return {
    app: {
      agentId: '',
      appId: saved ? 'cli_saved' : '',
      corpId: '',
      enabled: saved,
      groups: saved ? [{ id: 'oc_1', name: '运维群' }] : [],
      hasSecret: saved,
      identitySourceId: '0',
      privateMessage: false,
      robotCode: '',
    },
    platform,
    webhook: { enabled: saved, hasSecret: false, hasUrl: saved },
  };
}

it('edits both ways of a chat platform together and keeps saved credentials when left blank', async () => {
  api.channels.mockResolvedValue({
    items: [{ bot: botView('feishu', true), channel: 'feishu', id: '9007199254740997', status: 1 }],
  });
  api.saveBot.mockResolvedValue({});
  const host = await mount(Channels);
  expect(host.textContent).toContain('bot.webhookTitle');
  expect(host.textContent).toContain('bot.appTitle');
  button(host, '配置渠道').click();
  await flush();
  const drawer = document.querySelector<HTMLElement>('.ant-drawer')!;
  expect(drawer.textContent).toContain('bot.bothHint');
  expect(drawer.textContent).toContain('bot.privateMessage');
  for (const input of drawer.querySelectorAll<HTMLInputElement>('input[type="password"]')) {
    expect(input.value).toBe('');
  }
  document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
  await flush();
  expect(api.save).not.toHaveBeenCalled();
  expect(api.saveBot).toHaveBeenCalledWith({
    config: expect.objectContaining({
      app: expect.objectContaining({
        appId: 'cli_saved',
        enabled: true,
        groups: [{ id: 'oc_1', name: '运维群' }],
        secret: '',
      }),
      platform: 'feishu',
      webhook: { enabled: true, secret: '', webhookUrl: '' },
    }),
    status: 1,
  });
});

describe('notification center interactions', () => {
  it('keeps batch controls visible, submits selected string IDs and searches message contents', async () => {
    const host = await mount(Inbox);
    expect(api.inbox).toHaveBeenCalledTimes(1);
    const batch = button(host, '所选已读');
    expect(batch.disabled).toBe(true);
    host.querySelector<HTMLInputElement>('.ant-table-thead input[type="checkbox"]')!.click();
    await flush();
    expect(batch.disabled).toBe(false);
    batch.click();
    await flush();
    expect(api.batch).toHaveBeenCalledWith([item.id]);
    expect(api.changed).toHaveBeenCalledTimes(1);
    expect(api.inbox).toHaveBeenCalledTimes(2);
    const input = host.querySelector<HTMLInputElement>('input[placeholder="搜索通知标题或内容"]')!;
    input.value = '需要检查';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();
    host
      .querySelector('form')!
      .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    await flush();
    expect(api.inbox).toHaveBeenLastCalledWith(
      expect.objectContaining({ keyword: '需要检查', page: 1 }),
    );
  });
  it('dismisses the selected inbox rows only after confirmation', async () => {
    const host = await mount(Inbox);
    const dismiss = button(host, 'operations.common.batchDismiss');
    expect(dismiss.disabled).toBe(true);
    host.querySelector<HTMLInputElement>('.ant-table-thead .ant-checkbox-input')!.click();
    await flush();
    const current = button(host, 'operations.common.batchDismiss');
    expect(current.disabled).toBe(false);
    current.click();
    await flush();
    expect(api.dismiss).not.toHaveBeenCalled();
    await vi.waitFor(() =>
      expect(document.querySelector('.ant-popover .ant-btn-primary')).toBeTruthy(),
    );
    document.querySelector<HTMLButtonElement>('.ant-popover .ant-btn-primary')!.click();
    await vi.waitFor(() => expect(api.dismiss).toHaveBeenCalledWith([item.id]));
    await flush();
    expect(api.changed).toHaveBeenCalledTimes(1);
    expect(dismiss.disabled).toBe(true);
  });
  it('loads the selected private detail and marks it read', async () => {
    const host = await mount(Inbox);
    button(host, item.title).click();
    await flush();
    expect(api.detail).toHaveBeenCalledWith(item.id);
    expect(api.read).toHaveBeenCalledWith(item.id);
    expect(document.querySelector('.ant-drawer-body')?.textContent).toContain(item.content);
  });
  it('hides channel editing without permission and preserves blank secret semantics when editing', async () => {
    api.manage = false;
    const readOnly = await mount(Channels);
    expect(readOnly.textContent).not.toContain('配置渠道');
    api.manage = true;
    const host = await mount(Channels);
    button(host, '配置渠道').click();
    await flush();
    const secret = document.querySelector<HTMLInputElement>('input[type="password"]')!;
    expect(secret.value).toBe('');
    expect(secret.placeholder).toContain('留空保持');
    document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
    await flush();
    expect(api.save).toHaveBeenCalledWith(
      expect.objectContaining({ channel: 'email', password: '', token: '' }),
    );
  });
});

it('shows every channel and runs a clearly identified simulation without saving configuration', async () => {
  api.channels.mockResolvedValue({
    items: ['inbox', 'email', 'sms', ...botChannels, 'webhook'].map((channel) => ({
      bot: botChannels.includes(channel) ? botView(channel) : null,
      channel,
      id: '0',
      status: channel === 'inbox' ? 1 : 2,
    })),
  });
  api.simulate.mockResolvedValue({
    mode: 'simulation',
    status: 'unknown',
    request: '{"event":"notification.published"}',
  });
  const host = await mount(Channels);
  expect(host.querySelectorAll('article')).toHaveLength(9);
  const card = [...host.querySelectorAll('article')].find((node) =>
    node.textContent?.includes('Telegram'),
  )!;
  // 企业聊天软件在配置里发真实的测试消息，不做模拟。
  expect(card.textContent).not.toContain('模拟测试');
  const webhook = [...host.querySelectorAll('article')].at(-1)!;
  button(webhook, '模拟测试').click();
  await flush();
  expect(document.querySelector('.ant-modal-body')?.textContent).toContain('不发送真实通知');
  button(document, '运行模拟').click();
  await flush();
  expect(api.simulate).toHaveBeenCalledWith(
    expect.objectContaining({ channel: 'webhook', outcome: 'accepted' }),
  );
  expect(document.querySelector('.ant-modal-body')?.textContent).toContain('结果待确认');
  expect(api.save).not.toHaveBeenCalled();
});
it('configures cloud SMS providers with write-only secrets and re-entry after switching provider', async () => {
  api.channels.mockResolvedValue({
    items: [
      {
        channel: 'sms',
        status: 1,
        provider: 'aliyun',
        accessKeyId: 'LTAIfixtureAccessKey',
        apiHost: 'dysmsapi.aliyuncs.com',
        sdkAppId: '',
        region: '',
        hasSecret: true,
        hasEndpoint: false,
      },
    ],
  });
  const host = await mount(Channels);
  expect(host.textContent).toContain('阿里云短信');
  button(host, '配置渠道').click();
  await flush();
  const modal = () => document.querySelector<HTMLElement>('.ant-drawer')!;
  expect(modal().textContent).toContain('AccessKey Secret');
  expect(modal().textContent).not.toContain('短信 HTTP 网关地址');
  const secret = modal().querySelector<HTMLInputElement>('input[type="password"]')!;
  expect(secret.value).toBe('');
  expect(secret.placeholder).toContain('留空保持');
  const accessKeyId = modal().querySelector<HTMLInputElement>(
    'input.ant-input[autocomplete="off"]',
  )!;
  expect(accessKeyId.value).toBe('LTAIfixtureAccessKey');
  document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
  await flush();
  expect(api.save).toHaveBeenLastCalledWith(
    expect.objectContaining({
      channel: 'sms',
      provider: 'aliyun',
      accessKeyId: 'LTAIfixtureAccessKey',
      accessKeySecret: '',
      apiHost: 'dysmsapi.aliyuncs.com',
    }),
  );

  button(host, '配置渠道').click();
  await flush();
  modal()
    .querySelector<HTMLElement>('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
    .find((option) => option.textContent?.includes('腾讯云短信'))!
    .click();
  await flush();
  expect(modal().textContent).toContain('SecretKey');
  expect(modal().textContent).toContain('短信应用 SdkAppId');
  const tencentSecret = modal().querySelector<HTMLInputElement>('input[type="password"]')!;
  expect(tencentSecret.placeholder).not.toContain('留空保持');
  const secretId = modal().querySelector<HTMLInputElement>('input.ant-input[autocomplete="off"]')!;
  expect(secretId.value).toBe('');
  document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
  await flush();
  expect(api.save).toHaveBeenLastCalledWith(
    expect.objectContaining({
      channel: 'sms',
      provider: 'tencent',
      accessKeyId: '',
      accessKeySecret: '',
    }),
  );
});
it('previews template variables as text and keeps management unavailable to read-only roles', async () => {
  api.manage = false;
  api.templates.mockResolvedValue({
    items: [
      {
        id: '123',
        name: '流程提醒',
        code: 'flow',
        title: `\${name}`,
        content: '消息',
        channels: ['inbox'],
        variables: ['name'],
        status: 1,
      },
    ],
    total: 1,
  });
  api.preview.mockResolvedValue({ title: '<script>alert(1)</script>', content: '测试内容' });
  const host = await mount(Templates);
  expect(host.textContent).not.toContain('新建模板');
  button(host, '预览').click();
  await flush();
  const dialog = document.querySelector('.ant-modal')!;
  const input = dialog.querySelector<HTMLInputElement>('input')!;
  input.value = 'Alice';
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
  button(dialog, '预览').click();
  await flush();
  expect(api.preview).toHaveBeenCalledWith(
    expect.objectContaining({ variables: { name: 'Alice' } }),
  );
  expect(dialog.textContent).toContain('<script>alert(1)</script>');
  expect(dialog.querySelector('script')).toBeNull();
});
