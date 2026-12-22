import type { BotConfigView, BotConfigForm as BotForm } from '#/api/bot';

import { createApp, defineComponent, h, nextTick, ref } from 'vue';

import Antd from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import BotConfigForm from '../bot-config/bot-config-form.vue';
import { botFormFrom, missingBotField } from '../bot-config/form';

const api = vi.hoisted(() => ({
  bindCancel: vi.fn(),
  bindStart: vi.fn(),
  bindStatus: vi.fn(),
  groups: vi.fn(),
  test: vi.fn(),
}));
vi.mock('#/api/bot', () => ({
  cancelBotBindApi: api.bindCancel,
  checkBotApi: vi.fn(),
  createBotGroupApi: vi.fn(),
  getBotBindStatusApi: api.bindStatus,
  getBotGroupsApi: api.groups,
  resetBotLookupsApi: vi.fn(),
  startBotBindApi: api.bindStart,
  testBotApi: api.test,
}));
vi.mock('#/api/system/identity-source', () => ({ getIdentitySourcesApi: vi.fn() }));
vi.mock('#/api/system/user', () => ({ getUserListApi: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => false }) }));
vi.mock('@vben/icons', () => ({ IconifyIcon: { render: () => null } }));

const cleanup: (() => void)[] = [];
async function flush() {
  for (let i = 0; i < 3; i++) {
    await nextTick();
    await Promise.resolve();
  }
}
async function mount(form: BotForm, props: Record<string, unknown> = {}) {
  const value = ref(form);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(
    defineComponent({
      setup: () => () =>
        h(BotConfigForm, {
          configId: '0',
          owner: 'alert',
          ...props,
          'onUpdate:value': (next: BotForm) => (value.value = next),
          value: value.value,
        }),
    }),
  );
  app.use(Antd);
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
  return { host, value };
}
function click(host: ParentNode, text: string) {
  const target = [...host.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.trim() === text,
  );
  expect(target, text).toBeDefined();
  target!.click();
}
function savedView(): BotConfigView {
  return {
    app: {
      agentId: '',
      appId: 'cli_a',
      corpId: '',
      enabled: true,
      groups: [],
      hasSecret: true,
      identitySourceId: '0',
      privateMessage: false,
      robotCode: '',
    },
    platform: 'feishu',
    webhook: { enabled: true, hasSecret: false, hasUrl: true },
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  api.bindCancel.mockResolvedValue({});
});
afterEach(() => {
  cleanup.splice(0).forEach((close) => close());
  document.body.innerHTML = '';
  vi.useRealTimers();
});

describe('bot configuration form', () => {
  it('requires one way and accepts blank credentials only when they are already saved', () => {
    const form = botFormFrom('feishu');
    expect(missingBotField(form)).toBe('bot.enableOne');
    form.webhook.enabled = true;
    expect(missingBotField(form)).toBe('bot.webhookUrlRequired');
    const kept = botFormFrom('feishu', savedView());
    expect(kept.app.secret).toBe('');
    expect(missingBotField(kept, savedView())).toBeUndefined();
    // 换了平台就是另一个应用，不能沿用旧密钥。
    const moved = botFormFrom('lark', savedView());
    moved.app.enabled = true;
    moved.app.appId = 'cli_b';
    expect(missingBotField(moved, savedView())).toBe('bot.secretRequired');
  });

  it('shows the result of every destination after a test message', async () => {
    api.test.mockResolvedValue({
      items: [
        { name: '群机器人地址', reason: '', status: 'sent' },
        { name: '运维群', reason: '机器人不在这个群里', status: 'failed' },
      ],
    });
    const { host } = await mount(botFormFrom('feishu', savedView()), { saved: savedView() });
    click(host, 'bot.test');
    await flush();
    const results = host.querySelector('[data-test="bot-results"]')!;
    expect(results.textContent).toContain('bot.testStatus.sent');
    expect(results.textContent).toContain('机器人不在这个群里');
  });

  it('hides group addresses, groups and test messages for modules that only send privately', async () => {
    const { host } = await mount(botFormFrom('wecom'), { appOnly: true, owner: 'flow' });
    expect(host.textContent).not.toContain('bot.webhookTitle');
    expect(host.textContent).not.toContain('bot.groups');
    expect(host.textContent).toContain('Corp ID');
  });

  it('adds a DingTalk group only after the administrator confirms the group that sent the code', async () => {
    vi.useFakeTimers();
    api.bindStart.mockResolvedValue({ code: '123456', expiresAt: '', id: 'b1' });
    api.bindStatus
      .mockResolvedValueOnce({
        group: { id: '', name: '' },
        reason: '',
        sender: '',
        status: 'waiting',
      })
      .mockResolvedValueOnce({
        group: { id: 'cid-1', name: '运维群' },
        reason: '',
        sender: '张三',
        status: 'found',
      });
    const form = botFormFrom('dingtalk');
    form.app.enabled = true;
    const { host, value } = await mount(form);
    click(host, 'bot.bindGroup');
    await flush();
    expect(host.querySelector('[data-test="bot-bind"]')!.textContent).toContain('123456');
    await vi.advanceTimersByTimeAsync(4000);
    await flush();
    expect(value.value.app.groups).toEqual([]);
    click(host, 'bot.bindConfirm');
    await flush();
    expect(value.value.app.groups).toEqual([{ id: 'cid-1', name: '运维群' }]);
    expect(api.bindCancel).toHaveBeenCalledWith('b1');
  });
});
