import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo');
const source = (path: string) => readFileSync(join(appRoot, path), 'utf8');

describe('job center frontend contract', () => {
  it('keeps Task Center focused on Task Agent configuration, jobs, executions, and alerts', () => {
    const routes = source('src/router/routes/modules/task-center.ts');
    for (const child of ['overview', 'jobs', 'configuration', 'executions', 'alerts']) {
      expect(routes).toContain(`path: '/task-center/${child}'`);
      expect(routes).toContain(`#/views/task-center/${child}/index.vue`);
    }
    expect(routes).not.toContain('/task-center/agents');
    expect(source('src/api/job-center/index.ts')).not.toMatch(/executor[-_ ]?group/i);
  });

  it('owns Task Agent execution defaults and remote configuration', () => {
    const api = source('src/api/job-center/index.ts');
    const page = source('src/views/task-center/configuration/index.vue');
    for (const endpoint of [
      '/admin/job-center/agent-configurations',
      '/admin/job-center/agent-configurations/save',
      '/admin/job-center/environments/options',
    ]) {
      expect(api).toContain(endpoint);
    }
    for (const field of [
      'blockStrategy',
      'maxConcurrency',
      'routeStrategy',
      'settingsText',
      'trustedExecution',
    ]) {
      expect(page).toContain(field);
    }
    expect(page).toContain(`v-access:code="'job-center:configuration:manage'"`);
    expect(page).toContain('diagnosticIntervalSeconds');
    expect(page).toContain('diagnosticRetentionDays');
  });

  it('uses runtime environments and Agent label selectors for job routing', () => {
    const api = source('src/api/job-center/index.ts');
    const jobs = source('src/views/task-center/jobs/index.vue');
    const editor = source('src/views/task-center/jobs/editor-drawer.vue');
    expect(api).toContain('environmentId: string');
    expect(api).toContain('agentSelector: Record<string, string>');
    expect(jobs).toContain('getTaskEnvironmentOptionsApi');
    expect(jobs).toContain('filters.environmentId');
    expect(editor).toContain('formState.value.environmentId');
    expect(editor).toContain('agentSelectorText');
    expect(editor).toContain('item.trustedExecution');
    expect(editor).not.toMatch(/executor[-_ ]?group/i);
  });

  it('gates script execution behind both permission and trusted environment', () => {
    const editor = source('src/views/task-center/jobs/editor-drawer.vue');
    const jobs = source('src/views/task-center/jobs/index.vue');
    const executions = source('src/views/task-center/executions/index.vue');
    expect(editor).toContain('job-center:job:script');
    expect(editor).toContain('scriptHandlerSelected');
    expect(editor).toContain('environment?.trustedExecution');
    expect(jobs).toContain('!isScriptJob(record) || canManageScripts');
    expect(executions).toContain("record.handlerType === 'http' || canManageScripts.value");
    expect(executions).toContain('v-if="canRetry(record)"');
    const configuration = source('src/views/task-center/configuration/index.vue');
    expect(configuration).toContain('canManageScripts');
    expect(configuration).toContain('trustedExecutionPermissionMissing');
  });

  it('does not expose a non-functional custom handler name', () => {
    const editor = source('src/views/task-center/jobs/editor-drawer.vue');
    const api = source('src/api/job-center/index.ts');
    const jobs = source('src/views/task-center/jobs/index.vue');
    expect(editor).not.toContain('handlerName');
    expect(api).not.toContain('handlerName');
    expect(jobs).not.toContain('handlerName');
  });

  it('keeps scheduling independent from manual, API, and parent triggers', () => {
    const editor = source('src/views/task-center/jobs/editor-drawer.vue');
    const jobs = source('src/views/task-center/jobs/index.vue');
    expect(editor).toContain("triggerType: 'cron'");
    expect(editor).toContain("timezone: 'Asia/Shanghai'");
    expect(editor).not.toContain('formState.scheduleType');
    expect(jobs).toContain('record.apiTriggerEnabled');
    expect(jobs).not.toContain("record.triggerType === 'api'");
    expect(jobs).toContain('triggerParamsText');
    expect(jobs).toContain('JSON.parse(triggerParamsText.value');
    expect(jobs).toContain('triggeringJob.value.id');
  });

  it('guards every mutating Task Center action with access codes', () => {
    const jobs = source('src/views/task-center/jobs/index.vue');
    const alerts = source('src/views/task-center/alerts/rules-panel.vue');
    const executions = source('src/views/task-center/executions/index.vue');
    for (const code of [
      'job-center:job:add',
      'job-center:job:edit',
      'job-center:job:delete',
      'job-center:job:status',
      'job-center:job:trigger',
      'open-api:token:list',
    ]) {
      expect(jobs).toContain(`v-access:code="'${code}'"`);
    }
    expect(jobs).toContain(`v-access:code="'job-center:alert:manage'"`);
    expect(alerts).toContain(`v-access:code="'job-center:alert:manage'"`);
    for (const code of ['job-center:execution:cancel', 'job-center:execution:retry']) {
      expect(executions).toContain(`v-access:code="'${code}'"`);
    }
  });

  it('keeps each alert rule on one channel and validates receiver type', () => {
    const api = source('src/api/job-center/index.ts');
    const alerts = source('src/views/task-center/alerts/rules-panel.vue');
    expect(api).toContain("export type AlertChannel = 'email' | 'inbox' | 'webhook'");
    expect(api).toContain('channel: AlertChannel');
    expect(api).not.toContain('channels: AlertChannel[]');
    expect(alerts).toContain('isValidAlertReceiver');
    expect(alerts).toContain('formState.value.receivers = []');
    expect(alerts).not.toContain('legacyMultipleChannels');
  });

  it('streams execution changes while detail is open and renders final result', () => {
    const detail = source('src/views/task-center/executions/detail-drawer.vue');
    const api = source('src/api/job-center/index.ts');
    for (const contract of [
      'setInterval',
      'clearInterval',
      'onUnmounted',
      'getExecutionLogsApi',
      'getExecutionDetailApi',
      'requestSnapshot',
      'SNAPSHOT_MIN_INTERVAL_MS',
      'subscribeExecutionLogsApi',
      'executionLogKey',
      'formattedResult',
    ]) {
      expect(detail).toContain(contract);
    }
    expect(detail).not.toContain('terminalGracePolls');
    expect(detail).not.toContain('terminalIdlePolls');
    expect(detail).not.toContain('if (terminal.value) stopPolling()');
    expect(detail).not.toContain('(terminal.value && !force)');
    expect(detail).toContain('terminal.value = result.terminal && !result.hasMore');
    expect(detail).toContain(':key="executionLogKey(item)"');
    expect(detail).toContain(
      '`${props.execution?.id}:${item.shardIndex}:${item.attemptNo}:${item.seq}`',
    );
    expect(detail).not.toContain('loadLogs();\n  timer = setInterval(loadLogs');
    expect(api).toContain('/admin/job-center/executions/logs/stream');
    expect(api).toContain("Accept: 'text/event-stream'");
  });

  it('mirrors server limits and reads full shard output on demand', () => {
    const api = source('src/api/job-center/index.ts');
    const detail = source('src/views/task-center/executions/detail-drawer.vue');
    const editor = source('src/views/task-center/jobs/editor-drawer.vue');
    const alerts = source('src/views/task-center/alerts/rules-panel.vue');
    expect(api).toContain("executionShardResult: '/admin/job-center/executions/shard-result'");
    expect(detail).toContain('getExecutionShardResultApi(executionId, shardId)');
    expect(editor).toContain(':max="MAX_JOB_SHARD_COUNT"');
    expect(editor).toContain(':min="MIN_SCHEDULE_INTERVAL_SECONDS"');
    expect(alerts).toContain('values.length > MAX_ALERT_RECEIVERS');
    expect(alerts).toContain(':min="MIN_ALERT_COOLDOWN_SECONDS"');
  });

  it('allows each parent dependency to select its trigger condition', () => {
    const editor = source('src/views/task-center/jobs/editor-drawer.vue');
    expect(editor).toContain('dependencyConditionOptions');
    expect(editor).toContain('dependency.condition');
    expect(editor).toContain('dependency.jobId');
    expect(editor).not.toContain(
      "dependencies: dependencyJobIds.value.map((jobId) => ({ condition: 'success'",
    );
  });

  it('keeps table headers reactive to runtime locale changes', () => {
    const executions = source('src/views/task-center/executions/index.vue');
    const events = source('src/views/task-center/alerts/events-panel.vue');
    expect(executions).toContain('const columns = computed(() =>');
    expect(events).toContain('const columns = computed(() =>');
  });

  it('wires alert delivery records and failed retry permission', () => {
    const api = source('src/api/job-center/index.ts');
    const events = source('src/views/task-center/alerts/events-panel.vue');
    expect(api).toContain("alertEvents: '/admin/job-center/alert-events'");
    expect(api).toContain('retryAlertEventApi');
    expect(events).toContain("record.status === 'failed'");
    expect(events).toContain(`v-access:code="'job-center:alert:manage'"`);
    expect(events).not.toContain('record.payload');
    expect(events).toContain('loadAllRules');
    expect(events).not.toContain('pageSize: 200');
  });

  it('provides complete API trigger instructions and execution filters', () => {
    const jobs = source('src/views/task-center/jobs/index.vue');
    const executions = source('src/views/task-center/executions/index.vue');
    expect(jobs).toContain('/api-management/tokens');
    expect(jobs).not.toContain('getJobApiCredentialApi');
    const apiManagement = source('src/views/api-management/index.vue');
    expect(apiManagement).toContain("detail.code === 'openapi:job:trigger'");
    expect(apiManagement).toContain('requestId');
    expect(apiManagement).toContain('Authorization: Bearer');
    expect(executions).toContain('filters.triggerType');
    expect(executions).toContain('startedRange');
    expect(executions).toContain('startedFrom');
    expect(executions).toContain('startedTo');
  });

  it('paginates alert rules instead of truncating them', () => {
    const rules = source('src/views/task-center/alerts/rules-panel.vue');
    expect(rules).toContain('const pagination = reactive');
    expect(rules).toContain('@change="tableChange"');
    expect(rules).not.toContain(':pagination="false"');
    expect(rules).not.toContain('pageSize: 200');
  });

  it('ships Chinese and English Task Center translations without executor UI keys', () => {
    for (const locale of ['zh-CN', 'en-US']) {
      const messages = JSON.parse(source(`src/locales/langs/${locale}/task-center.json`));
      expect(messages.jobs.environment).toBeTruthy();
      expect(messages.jobs.agentSelector).toBeTruthy();
      expect(messages.jobs.agentSelectorHint).not.toContain('{"');
      expect(messages.executions.title).toBeTruthy();
      expect(messages.alertRules.title).toBeTruthy();
      expect(messages.agents).toBeUndefined();
      expect(messages.executorGroups).toBeUndefined();
    }
  });
});
