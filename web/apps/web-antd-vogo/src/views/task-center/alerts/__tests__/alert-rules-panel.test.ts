import type { JobCenterApi } from '#/api/job-center';

import { createApp, h, nextTick } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import AlertRulesPanel from '../rules-panel.vue';

const api = vi.hoisted(() => ({ rules: vi.fn(), save: vi.fn() }));
vi.mock('@vben/access', () => ({ useAccess: () => ({ hasAccessByCodes: () => true }) }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('#/api/job-center', () => ({
  deleteAlertRuleApi: vi.fn(),
  getAlertRulesApi: api.rules,
  createAlertRuleApi: api.save,
  updateAlertRuleApi: api.save,
  setAlertRuleStatusApi: vi.fn(),
}));
vi.mock('#/components/alert-bot/alert-bot-manager.vue', () => ({
  default: { render: () => null },
}));
vi.mock('#/components/alert-bot/alert-bot-select.vue', () => ({
  default: {
    emits: ['update:botIds', 'update:userIds'],
    props: ['botIds', 'userIds'],
    template: `<button type="button" @click="$emit('update:botIds', ['7'])">pick bot {{ botIds.join() }}</button>`,
  },
}));
vi.mock('#/composables/use-field-access', () => ({ useFieldAccess: vi.fn() }));
vi.mock('#/components/table-batch-actions.vue', () => ({ default: { render: () => null } }));
vi.mock('#/components/table-status-switch.vue', () => ({ default: { render: () => null } }));

function ruleOf(overrides: Partial<JobCenterApi.AlertRule>): JobCenterApi.AlertRule {
  return {
    botIds: [],
    botUserIds: [],
    channel: 'email',
    cooldownSeconds: 300,
    createdAt: '',
    createdBy: '0',
    createdByName: '',
    eventTypes: ['failed'],
    id: '31',
    jobId: '0',
    jobName: '',
    name: 'Failure alert',
    receivers: ['ops@example.com'],
    status: 'enabled',
    updatedAt: '',
    updatedBy: '0',
    updatedByName: '',
    ...overrides,
  };
}

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountPanel(rules: JobCenterApi.AlertRule[], total = rules.length) {
  api.rules.mockResolvedValue({ items: rules, total });
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp({ render: () => h(AlertRulesPanel, { jobs: [] }) });
  app.use(Antd);
  app.directive('access', {});
  app.mount(host);
  cleanup.push(() => {
    app.unmount();
    host.remove();
  });
  await flush();
}

async function clickButton(text: string, root: ParentNode = document) {
  const target = [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (item) => item.textContent?.trim() === text,
  );
  expect(target, text).toBeDefined();
  target!.click();
  await flush();
}

async function editFirstRule() {
  await clickButton('task-center.jobs.edit', document.querySelector('.ant-table-tbody')!);
}

function formItem(label: string) {
  return [...document.querySelectorAll<HTMLElement>('.ant-drawer .ant-form-item')].find(
    (item) => item.querySelector('.ant-form-item-label')?.textContent?.trim() === label,
  );
}

const receiverLabels: Record<JobCenterApi.AlertRule['channel'], string> = {
  bot: 'bot.alertBots',
  email: 'task-center.alertRules.emailReceivers',
  inbox: 'notification-center.inboxReceivers',
  webhook: 'task-center.alertRules.webhookReceivers',
};

function receiverField(channel: JobCenterApi.AlertRule['channel']) {
  const item = formItem(receiverLabels[channel]);
  expect(item, channel).toBeDefined();
  return item!;
}

function receiverTags(channel: JobCenterApi.AlertRule['channel']) {
  return [...receiverField(channel).querySelectorAll('.ant-select-selection-item')].map((tag) =>
    tag.textContent?.trim(),
  );
}

async function chooseChannel(label: string) {
  formItem('task-center.alertRules.channel')!
    .querySelector<HTMLElement>('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
    .toReversed()
    .find((option) => option.textContent?.trim() === label)!
    .click();
  await flush();
}

async function submit() {
  document.querySelector<HTMLButtonElement>('.ant-drawer-footer .ant-btn-primary')!.click();
  await flush();
}

// 收集测试期间没有被处理的 Promise 错误。
function collectUnhandledRejections() {
  const reasons: unknown[] = [];
  const collect = (reason: unknown) => reasons.push(reason);
  process.on('unhandledRejection', collect);
  cleanup.push(() => process.off('unhandledRejection', collect));
  return reasons;
}

function validationErrors() {
  return [...document.querySelectorAll('.ant-drawer .ant-form-item-explain-error')].map((error) =>
    error.textContent?.trim(),
  );
}

beforeEach(() => {
  api.save.mockResolvedValue({});
  vi.spyOn(message, 'success').mockImplementation(() => ({}) as never);
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('task alert rules', () => {
  it('renders exactly one receiver field for the selected channel', async () => {
    await mountPanel([]);
    await clickButton('task-center.alertRules.add');
    expect(receiverField('email').querySelectorAll('.ant-select')).toHaveLength(1);

    await chooseChannel('Webhook');
    expect(formItem(receiverLabels.email)).toBeUndefined();
    expect(receiverField('webhook').querySelectorAll('.ant-select')).toHaveLength(1);

    await chooseChannel('notification-center.inbox');
    expect(receiverField('inbox').querySelectorAll('.ant-select')).toHaveLength(1);
  });

  it('stops at form validation without saving or leaving an unhandled error', async () => {
    const unhandled = collectUnhandledRejections();
    await mountPanel([]);
    await clickButton('task-center.alertRules.add');

    await submit();

    expect(validationErrors()).not.toEqual([]);
    expect(unhandled).toEqual([]);
    expect(api.save).not.toHaveBeenCalled();
  });

  it('clears receivers of the previous channel when the channel changes', async () => {
    await mountPanel([ruleOf({ channel: 'email', receivers: ['ops@example.com'] })]);
    await editFirstRule();
    expect(receiverTags('email')).toEqual(['ops@example.com']);

    await chooseChannel('Webhook');
    expect(receiverTags('webhook')).toEqual([]);
    await submit();

    expect(validationErrors()).toContain('task-center.validation.alertReceivers');
    expect(api.save).not.toHaveBeenCalled();
  });

  it('asks for alert bots instead of receivers on the bot channel', async () => {
    await mountPanel([ruleOf({ botIds: ['7'], botUserIds: ['8'], channel: 'bot', receivers: [] })]);
    await editFirstRule();
    expect(formItem(receiverLabels.bot)).toBeDefined();
    expect(formItem(receiverLabels.webhook)).toBeUndefined();

    await submit();

    expect(api.save).toHaveBeenCalledWith(
      expect.objectContaining({ botIds: ['7'], botUserIds: ['8'], channel: 'bot', receivers: [] }),
    );
  });

  it('saves a rule with one channel and receivers valid for that channel', async () => {
    await mountPanel([
      ruleOf({ channel: 'webhook', id: '31', receivers: ['https://hooks.example.com/job'] }),
    ]);
    await editFirstRule();

    await submit();

    expect(api.save).toHaveBeenCalledWith(
      expect.objectContaining({
        channel: 'webhook',
        id: '31',
        receivers: ['https://hooks.example.com/job'],
      }),
    );
  });

  it.each([
    ['webhook', 'http://hooks.example.com/job', 'task-center.validation.alertWebhookReceivers'],
    ['email', 'https://hooks.example.com/job', 'task-center.validation.alertEmailReceivers'],
    ['inbox', 'ops@example.com', 'notification-center.invalidInboxReceiver'],
  ] as const)('rejects a %s receiver of the wrong type', async (channel, receiver, error) => {
    await mountPanel([ruleOf({ channel, receivers: [receiver] })]);
    await editFirstRule();

    await submit();

    expect(validationErrors()).toContain(error);
    expect(api.save).not.toHaveBeenCalled();
  });

  it('rejects more receivers than the server accepts', async () => {
    const receivers = Array.from({ length: 21 }, (_, index) => `ops${index}@example.com`);
    await mountPanel([ruleOf({ channel: 'email', receivers })]);
    await editFirstRule();

    await submit();

    expect(validationErrors()).toContain('task-center.validation.alertReceiversLimit');
    expect(api.save).not.toHaveBeenCalled();
  });

  it('raises a cooldown below the server minimum to the minimum', async () => {
    await mountPanel([ruleOf({ cooldownSeconds: 300 })]);
    await editFirstRule();
    const cooldown = formItem('task-center.alertRules.cooldown')!.querySelector('input')!;
    cooldown.value = '10';
    cooldown.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();
    cooldown.dispatchEvent(new Event('blur'));
    await flush();

    await submit();

    expect(api.save).toHaveBeenCalledWith(expect.objectContaining({ cooldownSeconds: 60 }));
  });

  it('names the channel of each rule the same way as the channel select', async () => {
    await mountPanel([ruleOf({ channel: 'inbox', receivers: ['ops'] })]);

    const headers = [...document.querySelectorAll<HTMLElement>('.ant-table-thead th')].map((cell) =>
      cell.textContent?.trim(),
    );
    const cells = document.querySelectorAll<HTMLElement>('.ant-table-tbody tr.ant-table-row td');
    expect(cells[headers.indexOf('task-center.alertRules.channel')]?.textContent?.trim()).toBe(
      'notification-center.inbox',
    );
  });

  it('pages through all alert rules instead of showing only the first page', async () => {
    const firstPage = Array.from({ length: 20 }, (_, index) =>
      ruleOf({ id: `${index + 1}`, name: `Rule ${index + 1}` }),
    );
    await mountPanel(firstPage, 45);
    expect(api.rules).toHaveBeenCalledWith({ page: 1, pageSize: 20 });
    api.rules.mockResolvedValue({ items: [ruleOf({ id: '21', name: 'Rule 21' })], total: 45 });

    document.querySelector<HTMLElement>('.ant-pagination-item-2')!.click();
    await flush();

    expect(api.rules).toHaveBeenLastCalledWith({ page: 2, pageSize: 20 });
    const rows = document.querySelector('.ant-table-tbody')?.textContent ?? '';
    expect(rows).toContain('Rule 21');
    expect(rows).not.toContain('Rule 1');
  });
});
