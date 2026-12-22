import type { Slots } from 'vue';

import { createApp, h, nextTick } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import Channels from '../channels.vue';

const api = vi.hoisted(() => ({ channels: vi.fn(), save: vi.fn(), testEmail: vi.fn() }));
vi.mock('#/components/business-data-view.vue', () => ({
  default: {
    setup:
      (_: unknown, { slots }: { slots: Slots }) =>
      () =>
        h('main', slots.default?.()),
  },
}));
vi.mock('#/components/bot-config/bot-config-form.vue', () => ({
  default: { render: () => null },
}));
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }) }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));
vi.mock('#/locales', () => ({ $t: (key: string) => key.replace('notification-center.', '') }));
vi.mock('#/api/bot', () => ({ botPlatforms: [], updateNotificationBotChannelApi: vi.fn() }));
vi.mock('#/api/system/dict-data', () => ({
  getDictOptionsApi: vi.fn(async () => ({ items: {} })),
}));
vi.mock('#/api/notification-center', () => ({
  getNotificationChannelsApi: api.channels,
  simulateNotificationApi: vi.fn(),
  smsProviders: ['http', 'aliyun', 'tencent'],
  testNotificationEmailApi: api.testEmail,
  updateNotificationChannelApi: api.save,
}));

let close = () => {};
async function flush() {
  for (let i = 0; i < 3; i++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}
async function openDrawer(channel: Record<string, unknown>) {
  api.channels.mockResolvedValue({ items: [{ bot: null, id: '1', status: 1, ...channel }] });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(Channels) });
  app.use(Antd);
  app.mount(host);
  close = () => app.unmount();
  await flush();
  button(host, 'configure').click();
  await flush();
  return document.querySelector<HTMLElement>('.ant-drawer')!;
}
function button(host: ParentNode, text: string) {
  return [...host.querySelectorAll('button')].find((node) => node.textContent?.trim() === text)!;
}
async function save() {
  document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
  await flush();
}

beforeEach(() => {
  vi.clearAllMocks();
  api.save.mockResolvedValue({});
});
afterEach(() => {
  close();
  document.body.innerHTML = '';
});

it('sends a test email with the values in the form and shows why it failed, without saving', async () => {
  api.testEmail.mockResolvedValue({
    reason: 'SMTP 认证失败',
    receiver: '***@example.invalid',
    status: 'failed',
  });
  const drawer = await openDrawer({
    channel: 'email',
    from: 'notice@example.invalid',
    hasSecret: true,
    host: 'smtp.example.invalid',
    port: 587,
    tlsMode: 'starttls',
    username: 'fixture',
  });
  const host = drawer.querySelector<HTMLInputElement>('input[type="text"]')!;
  host.value = 'smtp.changed.invalid';
  host.dispatchEvent(new Event('input', { bubbles: true }));
  await nextTick();

  button(drawer, 'testEmail').click();
  await flush();

  expect(api.testEmail).toHaveBeenCalledWith({
    from: 'notice@example.invalid',
    host: 'smtp.changed.invalid',
    password: '',
    port: 587,
    tlsMode: 'starttls',
    username: 'fixture',
  });
  const result = drawer.querySelector('[data-test="email-result"]')!;
  expect(result.textContent).toContain('failed');
  expect(result.textContent).toContain('SMTP 认证失败');
  expect(result.textContent).toContain('***@example.invalid');
  expect(api.save).not.toHaveBeenCalled();
});

it('clears the saved webhook token only when asked to', async () => {
  const drawer = await openDrawer({
    channel: 'webhook',
    hasEndpoint: true,
    hasSecret: true,
    hasSigningSecret: false,
    targetName: '接收方',
  });
  const clear = [...drawer.querySelectorAll<HTMLElement>('.ant-checkbox-wrapper')].find((node) =>
    node.textContent?.includes('clearGatewayToken'),
  )!;
  expect(drawer.textContent).not.toContain('clearSigningSecret');
  clear.querySelector<HTMLInputElement>('input')!.click();
  await flush();
  await save();
  expect(api.save).toHaveBeenCalledWith(
    expect.objectContaining({ channel: 'webhook', clearToken: true, token: '' }),
  );
});

it('has nothing to clear while no webhook token is saved', async () => {
  const drawer = await openDrawer({ channel: 'webhook', hasEndpoint: true, hasSecret: false });
  expect(drawer.textContent).not.toContain('clearGatewayToken');
  await save();
  expect(api.save).toHaveBeenCalledWith(expect.objectContaining({ clearToken: false }));
});
