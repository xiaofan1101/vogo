import type { MockInstance } from 'vitest';

import type { JobCenterApi } from '#/api/job-center';

import { createApp, defineComponent, h, nextTick, ref } from 'vue';

import { getCurrentTimezone } from '@vben/utils';

import Antd, { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import JobEditorDrawer from '../editor-drawer.vue';

const api = vi.hoisted(() => ({
  codes: [] as string[],
  preview: vi.fn(),
  match: vi.fn(),
  detail: vi.fn(),
  save: vi.fn(),
  scripts: vi.fn(),
}));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.includes(code)),
  }),
}));
vi.mock('#/api/job-center', () => ({
  previewJobCronApi: api.preview,
  matchJobAgentsApi: api.match,
  getJobDetailApi: api.detail,
  getTaskEnvironmentScriptsApi: api.scripts,
  createJobApi: api.save,
  updateJobApi: api.save,
}));

const environments: JobCenterApi.TaskEnvironmentOption[] = [
  { code: 'prod', id: 'env-prod', isDefault: true, name: 'Production' },
  { code: 'ops', id: 'env-ops', isDefault: false, name: 'Operations' },
];
const echoScript: JobCenterApi.Script = {
  agentCount: 2,
  description: 'echo',
  digest: 'a'.repeat(64),
  name: 'example_echo',
  params: [
    {
      description: '',
      enum: null,
      max: null,
      maxLength: 200,
      min: null,
      name: 'message',
      pattern: '',
      required: true,
      type: 'string',
    },
    {
      description: '',
      enum: null,
      max: null,
      maxLength: 200,
      min: null,
      name: 'password',
      pattern: '',
      required: false,
      type: 'string',
    },
  ],
  timeoutSeconds: 60,
  type: 'python',
};
const referenceJobs: JobCenterApi.JobOption[] = [
  { code: 'extract', id: '11', name: 'Extract' },
  { code: 'load', id: '12', name: 'Load' },
];

const cleanup: (() => void)[] = [];

async function flush() {
  for (let n = 0; n < 6; n++) {
    await nextTick();
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function openNewJobEditor(job?: JobCenterApi.Job) {
  const open = ref(false);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(
    defineComponent({
      setup: () => () =>
        h(JobEditorDrawer, {
          environments,
          job,
          jobs: referenceJobs,
          open: open.value,
          'onUpdate:open': (value: boolean) => (open.value = value),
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
  open.value = true;
  await flush();
}

function formItem(label: string) {
  const item = [...document.querySelectorAll<HTMLElement>('.ant-drawer .ant-form-item')].find(
    (element) => element.querySelector('.ant-form-item-label')?.textContent?.trim() === label,
  );
  expect(item, label).toBeDefined();
  return item!;
}

async function typeInto(field: HTMLInputElement | HTMLTextAreaElement, value: string) {
  field.value = value;
  field.dispatchEvent(new Event('input', { bubbles: true }));
  await flush();
}

async function typeNumber(label: string, value: string) {
  const input = formItem(label).querySelector<HTMLInputElement>('input')!;
  await typeInto(input, value);
  input.dispatchEvent(new Event('blur'));
  await flush();
}

async function openTab(name: string) {
  [...document.querySelectorAll<HTMLElement>('.ant-drawer .ant-tabs-tab-btn')]
    .find((tab) => tab.textContent?.trim() === name)!
    .click();
  await flush();
}

async function chooseOption(select: HTMLElement, label: string) {
  select
    .querySelector<HTMLElement>('.ant-select-selector')!
    .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
  await flush();
  const option = [...document.querySelectorAll<HTMLElement>('.ant-select-item-option')]
    .toReversed()
    .find((item) => item.textContent?.trim() === label);
  expect(option, label).toBeDefined();
  option!.click();
  await flush();
}

async function fillRequiredBasics() {
  await typeInto(formItem('task-center.jobs.name').querySelector('input')!, 'Nightly sync');
  await typeInto(formItem('task-center.jobs.code').querySelector('input')!, 'nightly_sync');
}

async function fillCronSchedule(expression: string) {
  await openTab('task-center.editor.schedule');
  await typeInto(formItem('task-center.jobs.cronExpression').querySelector('input')!, expression);
}

async function fillHttpUrl() {
  await openTab('task-center.editor.execution');
  await typeInto(
    formItem('task-center.jobs.httpUrl').querySelector('input')!,
    'https://example.com/hook',
  );
}

function checkbox(label: string) {
  return formItem(label).querySelector<HTMLInputElement>('.ant-checkbox-input')!;
}

async function save() {
  [...document.querySelectorAll<HTMLButtonElement>('.ant-drawer button')]
    .find((button) => button.textContent?.trim() === 'task-center.editor.save')!
    .click();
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

function savedJob() {
  expect(api.save).toHaveBeenCalledTimes(1);
  return api.save.mock.calls[0]![0] as JobCenterApi.JobSaveParams;
}

let messageWarning: MockInstance<typeof message.warning>;
beforeEach(() => {
  api.save.mockResolvedValue({});
  api.preview.mockResolvedValue({ times: ['2026-12-02T02:00:00+08:00'] });
  api.match.mockResolvedValue({ matched: 2 });
  api.scripts.mockResolvedValue({ items: [echoScript] });
  vi.spyOn(message, 'success').mockImplementation(() => ({}) as never);
  messageWarning = vi.spyOn(message, 'warning').mockImplementation(() => ({}) as never);
});

afterEach(() => {
  cleanup.splice(0).forEach((dispose) => dispose());
  document.body.innerHTML = '';
  api.codes.splice(0);
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe('task job editor', () => {
  it('previews the generated Cron expression in the selected zone and clears stale results', async () => {
    await openNewJobEditor();
    await openTab('task-center.editor.schedule');
    document.querySelector<HTMLButtonElement>('[data-test="cron-generator-toggle"]')!.click();
    await flush();
    document.querySelector<HTMLButtonElement>('[data-test="cron-generator-apply"]')!.click();
    await flush();
    expect(api.preview).toHaveBeenCalledWith('0 0 2 * * *', getCurrentTimezone());
    expect(document.body.textContent).toContain('2026-12-02 02:00:00');
    await typeInto(formItem('task-center.jobs.timezone').querySelector('input')!, 'UTC');
    expect(document.body.textContent).not.toContain('2026-12-02 02:00:00');
    expect(api.save).not.toHaveBeenCalled();
  });

  it('shows five relative trigger times for a fixed interval and updates them before saving', async () => {
    await openNewJobEditor();
    await openTab('task-center.editor.schedule');
    await chooseOption(
      formItem('task-center.jobs.scheduleType'),
      'task-center.options.schedule.fixed_interval',
    );
    const offsets = () =>
      formItem('task-center.jobs.intervalSeconds').textContent?.match(/\+\d+ s/g);
    expect(offsets()).toEqual(['+60 s', '+120 s', '+180 s', '+240 s', '+300 s']);
    await typeNumber('task-center.jobs.intervalSeconds', '15');
    expect(offsets()).toEqual(['+15 s', '+30 s', '+45 s', '+60 s', '+75 s']);
    expect(api.preview).not.toHaveBeenCalled();
    expect(api.save).not.toHaveBeenCalled();
  });

  it('explains delay after completion without inventing future run times', async () => {
    await openNewJobEditor();
    await openTab('task-center.editor.schedule');
    await chooseOption(
      formItem('task-center.jobs.scheduleType'),
      'task-center.options.schedule.fixed_delay',
    );
    expect(formItem('task-center.jobs.intervalSeconds').textContent).toContain(
      'task-center.jobs.fixedDelayHint',
    );
    expect(document.body.textContent).not.toContain('system.texts.nextRuns');
    expect(api.preview).not.toHaveBeenCalled();
  });
  it('matches HTTP agents without sending the request URL, body or headers', async () => {
    await openNewJobEditor();
    await fillHttpUrl();
    const selector = formItem('task-center.jobs.agentSelector').querySelector('textarea')!;
    await typeInto(selector, '{"rack":"A"}');
    document.querySelector<HTMLButtonElement>('[data-test="match-agents"]')!.click();
    await flush();
    expect(api.match).toHaveBeenCalledWith({
      environmentId: 'env-prod',
      handlerType: 'http',
      agentSelector: { rack: 'A' },
    });
    expect(document.body.textContent).toContain('task-center.jobs.matchedAgents');
    await typeInto(selector, '{}');
    expect(document.body.textContent).not.toContain('task-center.jobs.matchedAgents');
  });

  it('routes a new job to the first runtime environment and saves its Agent label selector', async () => {
    await openNewJobEditor();
    await fillRequiredBasics();
    expect(formItem('task-center.jobs.environment').textContent).toContain('Production (prod)');
    await fillCronSchedule('0 0 2 * * *');
    await fillHttpUrl();
    await typeInto(
      formItem('task-center.jobs.agentSelector').querySelector('textarea')!,
      '{"region":"cn-east","tier":"batch"}',
    );

    await save();

    expect(savedJob()).toMatchObject({
      agentSelector: { region: 'cn-east', tier: 'batch' },
      environmentId: 'env-prod',
      handlerParams: { headers: {}, method: 'GET', url: 'https://example.com/hook' },
      secretParams: [],
    });
  });

  it('stops at form validation without saving or leaving an unhandled error', async () => {
    const unhandled = collectUnhandledRejections();
    await openNewJobEditor();

    await save();

    expect(document.querySelectorAll('.ant-drawer .ant-form-item-explain-error')).not.toHaveLength(
      0,
    );
    expect(unhandled).toEqual([]);
    expect(api.save).not.toHaveBeenCalled();
  });

  it('saves a built-in script with its plain and encrypted parameters', async () => {
    api.codes.push('job-center:job:script');
    await openNewJobEditor();
    await fillRequiredBasics();
    await fillCronSchedule('0 0 2 * * *');
    await openTab('task-center.editor.execution');
    await chooseOption(
      formItem('task-center.jobs.handlerType'),
      'task-center.options.handler.python',
    );
    expect(api.scripts).toHaveBeenCalledWith('env-prod');
    await chooseOption(formItem('task-center.jobs.script'), 'example_echo — echo');
    await typeInto(formItem('message').querySelector('input')!, 'hello');
    checkbox('password').click();
    await flush();
    await typeInto(
      formItem('password').querySelector<HTMLInputElement>('input[type="password"]')!,
      's3cret',
    );

    await save();

    expect(savedJob()).toMatchObject({
      handlerParams: { params: { message: 'hello' }, script: 'example_echo' },
      handlerType: 'python',
      secretParams: [{ name: 'password', value: 's3cret' }],
    });
  });

  it('keeps a saved encrypted value without sending it back', async () => {
    api.codes.push('job-center:job:script');
    api.detail.mockResolvedValue({
      agentSelector: {},
      apiTriggerEnabled: false,
      blockStrategy: 'inherit',
      code: 'echo',
      createdAt: '',
      cronExpression: '',
      dependencies: [],
      environmentId: 'env-prod',
      handlerParams: { params: { message: 'hi' }, script: 'example_echo' },
      handlerType: 'python',
      id: '21',
      maxConcurrency: 1,
      misfirePolicy: 'ignore',
      name: 'Echo',
      retryCount: 0,
      retryIntervalSeconds: 0,
      routeStrategy: 'inherit',
      secretParams: ['password'],
      shardCount: 1,
      status: 'enabled',
      timeoutSeconds: 0,
      timezone: 'Asia/Shanghai',
      triggerType: 'none',
      updatedAt: '',
    } satisfies JobCenterApi.JobDetail);
    await openNewJobEditor({ id: '21' } as JobCenterApi.Job);
    await openTab('task-center.editor.execution');

    expect(formItem('password').textContent).toContain('task-center.jobs.secretSaved');
    await save();

    expect(savedJob()).toMatchObject({
      handlerParams: { params: { message: 'hi' }, script: 'example_echo' },
      secretParams: [{ name: 'password' }],
    });
    expect(savedJob().secretParams[0]).not.toHaveProperty('value');
  });

  it('asks for the encrypted value again after the script changes', async () => {
    api.codes.push('job-center:job:script');
    api.scripts.mockResolvedValue({
      items: [echoScript, { ...echoScript, description: 'other', name: 'other_echo' }],
    });
    api.detail.mockResolvedValue({
      agentSelector: {},
      apiTriggerEnabled: false,
      blockStrategy: 'inherit',
      code: 'echo',
      createdAt: '',
      cronExpression: '',
      dependencies: [],
      environmentId: 'env-prod',
      handlerParams: { params: { message: 'hi' }, script: 'example_echo' },
      handlerType: 'python',
      id: '21',
      maxConcurrency: 1,
      misfirePolicy: 'ignore',
      name: 'Echo',
      retryCount: 0,
      retryIntervalSeconds: 0,
      routeStrategy: 'inherit',
      secretParams: ['password'],
      shardCount: 1,
      status: 'enabled',
      timeoutSeconds: 0,
      timezone: 'Asia/Shanghai',
      triggerType: 'none',
      updatedAt: '',
    } satisfies JobCenterApi.JobDetail);
    await openNewJobEditor({ id: '21' } as JobCenterApi.Job);
    await openTab('task-center.editor.execution');
    await chooseOption(formItem('task-center.jobs.script'), 'other_echo — other');
    await typeInto(formItem('message').querySelector('input')!, 'hi');

    expect(formItem('password').textContent).not.toContain('task-center.jobs.secretSaved');
    await save();

    expect(messageWarning).toHaveBeenCalledWith('task-center.validation.secretValue');
    expect(api.save).not.toHaveBeenCalled();
  });

  it('rejects an Agent label selector whose values are not strings', async () => {
    await openNewJobEditor();
    await fillRequiredBasics();
    await fillCronSchedule('0 0 2 * * *');
    await fillHttpUrl();
    await typeInto(
      formItem('task-center.jobs.agentSelector').querySelector('textarea')!,
      '{"replicas":3}',
    );

    await save();

    expect(messageWarning).toHaveBeenCalledWith('task-center.validation.agentSelector');
    expect(api.save).not.toHaveBeenCalled();
  });

  it('schedules a new job by cron in the interface time zone without any manual or API trigger', async () => {
    await openNewJobEditor();
    await fillRequiredBasics();
    await fillCronSchedule('0 */5 * * * *');
    await fillHttpUrl();

    await save();

    expect(savedJob()).toMatchObject({
      apiTriggerEnabled: false,
      cronExpression: '0 */5 * * * *',
      dependencies: [],
      timezone: getCurrentTimezone(),
      triggerType: 'cron',
    });
  });

  it('clamps shard count and schedule interval to the server limits', async () => {
    await openNewJobEditor();
    await fillRequiredBasics();
    await openTab('task-center.editor.schedule');
    await chooseOption(
      formItem('task-center.jobs.scheduleType'),
      'task-center.options.schedule.fixed_interval',
    );
    await typeNumber('task-center.jobs.intervalSeconds', '5');
    await fillHttpUrl();
    await typeNumber('task-center.jobs.shardCount', '5000');

    await save();

    expect(savedJob()).toMatchObject({
      intervalSeconds: 10,
      shardCount: 1000,
      triggerType: 'fixed_interval',
    });
  });

  it('saves the trigger condition chosen for each parent dependency', async () => {
    await openNewJobEditor();
    await fillRequiredBasics();
    await fillCronSchedule('0 0 2 * * *');
    await fillHttpUrl();
    await openTab('task-center.editor.alert');
    const addDependency = () =>
      [...document.querySelectorAll<HTMLButtonElement>('.ant-drawer button')]
        .find((button) => button.textContent?.trim() === 'task-center.jobs.addDependency')!
        .click();
    addDependency();
    await flush();
    addDependency();
    await flush();
    const rows = () => [
      ...formItem('task-center.jobs.dependencies').querySelectorAll<HTMLElement>('.ant-space'),
    ];
    expect(rows()).toHaveLength(2);
    await chooseOption(
      rows()[0]!.querySelectorAll<HTMLElement>('.ant-select')[0]!,
      'Extract (extract)',
    );
    await chooseOption(
      rows()[0]!.querySelectorAll<HTMLElement>('.ant-select')[1]!,
      'task-center.options.dependency.failure',
    );
    await chooseOption(rows()[1]!.querySelectorAll<HTMLElement>('.ant-select')[0]!, 'Load (load)');
    await chooseOption(
      rows()[1]!.querySelectorAll<HTMLElement>('.ant-select')[1]!,
      'task-center.options.dependency.completed',
    );

    await save();

    expect(savedJob().dependencies).toEqual([
      { condition: 'failure', jobId: '11' },
      { condition: 'completed', jobId: '12' },
    ]);
  });
});
