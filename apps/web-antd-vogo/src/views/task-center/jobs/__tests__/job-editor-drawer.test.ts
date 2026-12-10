import type { MockInstance } from 'vitest';

import type { JobCenterApi } from '#/api/job-center';

import { createApp, defineComponent, h, nextTick, ref } from 'vue';

import Antd, { message } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import JobEditorDrawer from '../editor-drawer.vue';

const api = vi.hoisted(() => ({ codes: [] as string[], detail: vi.fn(), save: vi.fn() }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));
vi.mock('@vben/access', () => ({
  useAccess: () => ({
    hasAccessByCodes: (codes: string[]) => codes.some((code) => api.codes.includes(code)),
  }),
}));
vi.mock('#/api/job-center', () => ({ getJobDetailApi: api.detail, saveJobApi: api.save }));

const environments: JobCenterApi.TaskEnvironmentOption[] = [
  { code: 'prod', id: 'env-prod', isDefault: true, name: 'Production', trustedExecution: false },
  { code: 'ops', id: 'env-ops', isDefault: false, name: 'Operations', trustedExecution: true },
  { code: 'edge', id: 'env-edge', isDefault: false, name: 'Edge', trustedExecution: false },
];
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

async function openNewJobEditor() {
  const open = ref(false);
  const host = document.createElement('div');
  document.body.append(host);
  const app = createApp(
    defineComponent({
      setup: () => () =>
        h(JobEditorDrawer, {
          environments,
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
  it('routes a new job to the first runtime environment and saves its Agent label selector', async () => {
    await openNewJobEditor();
    await fillRequiredBasics();
    expect(formItem('task-center.jobs.environment').textContent).toContain('Production (prod)');
    await fillCronSchedule('0 0 2 * * *');
    await openTab('task-center.editor.execution');
    await typeInto(
      formItem('task-center.jobs.agentSelector').querySelector('textarea')!,
      '{"region":"cn-east","tier":"batch"}',
    );

    await save();

    expect(savedJob()).toMatchObject({
      agentSelector: { region: 'cn-east', tier: 'batch' },
      environmentId: 'env-prod',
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

  it('offers script jobs only trusted runtime environments', async () => {
    api.codes.push('job-center:job:script');
    await openNewJobEditor();
    await fillRequiredBasics();
    await fillCronSchedule('0 0 2 * * *');
    await openTab('task-center.editor.execution');
    await chooseOption(
      formItem('task-center.jobs.handlerType'),
      'task-center.options.handler.shell',
    );
    await openTab('task-center.editor.basic');
    formItem('task-center.jobs.environment')
      .querySelector<HTMLElement>('.ant-select-selector')!
      .dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await flush();
    const environmentOptions = [
      ...document.querySelectorAll<HTMLElement>('.ant-select-item-option'),
    ].filter((option) =>
      ['Edge (edge)', 'Operations (ops)', 'task-center.jobs.untrustedEnvironment'].includes(
        option.textContent?.trim() ?? '',
      ),
    );
    expect(
      environmentOptions.map((option) => [
        option.textContent?.trim(),
        option.classList.contains('ant-select-item-option-disabled'),
      ]),
    ).toEqual([
      ['task-center.jobs.untrustedEnvironment', true],
      ['Operations (ops)', false],
    ]);
    environmentOptions[1]!.click();
    await flush();

    await save();

    expect(savedJob()).toMatchObject({ environmentId: 'env-ops', handlerType: 'shell' });
  });

  it('rejects an Agent label selector whose values are not strings', async () => {
    await openNewJobEditor();
    await fillRequiredBasics();
    await fillCronSchedule('0 0 2 * * *');
    await openTab('task-center.editor.execution');
    await typeInto(
      formItem('task-center.jobs.agentSelector').querySelector('textarea')!,
      '{"replicas":3}',
    );

    await save();

    expect(messageWarning).toHaveBeenCalledWith('task-center.validation.agentSelector');
    expect(api.save).not.toHaveBeenCalled();
  });

  it('schedules a new job by cron in Asia/Shanghai without any manual or API trigger', async () => {
    await openNewJobEditor();
    await fillRequiredBasics();
    await fillCronSchedule('0 */5 * * * *');

    await save();

    expect(savedJob()).toMatchObject({
      apiTriggerEnabled: false,
      cronExpression: '0 */5 * * * *',
      dependencies: [],
      timezone: 'Asia/Shanghai',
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
    await openTab('task-center.editor.execution');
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
