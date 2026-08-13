import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function source(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('job center frontend contract', () => {
  it('registers the task center as a backend-menu compatible top-level route', () => {
    const routes = source('../../router/routes/modules/task-center.ts');

    expect(routes).toContain("path: '/task-center'");
    expect(routes).toContain("redirect: '/task-center/overview'");
    expect(routes).toContain("path: '/task-center/overview'");
    expect(routes).toContain("path: '/task-center/jobs'");
    expect(routes).toContain("path: '/task-center/agents'");
    expect(routes).toContain("path: '/task-center/executions'");
    expect(routes).toContain("path: '/task-center/alerts'");
    expect(routes).toContain('#/views/task-center/overview/index.vue');
    expect(routes).toContain('#/views/task-center/jobs/index.vue');
    expect(routes).toContain('#/views/task-center/agents/index.vue');
    expect(routes).toContain('#/views/task-center/executions/index.vue');
    expect(routes).toContain('#/views/task-center/alerts/index.vue');
  });

  it('uses the job-center API namespace, string IDs and boolean flags', () => {
    const api = source('../../api/job-center/index.ts');

    for (const endpoint of [
      '/admin/job-center/overview',
      '/admin/job-center/executor-groups',
      '/admin/job-center/executor-groups/options',
      '/admin/job-center/executor-groups/save',
      '/admin/job-center/executor-groups/delete',
      '/admin/job-center/executor-groups/status',
      '/admin/job-center/agents',
      '/admin/job-center/agents/delete',
      '/admin/job-center/jobs',
      '/admin/job-center/jobs/options',
      '/admin/job-center/jobs/save',
      '/admin/job-center/jobs/delete',
      '/admin/job-center/jobs/detail',
      '/admin/job-center/jobs/status',
      '/admin/job-center/jobs/trigger',
      '/admin/job-center/jobs/api-credential',
      '/admin/job-center/executions',
      '/admin/job-center/executions/cancel',
      '/admin/job-center/executions/detail',
      '/admin/job-center/executions/retry',
      '/admin/job-center/executions/logs',
      '/admin/job-center/alert-rules',
      '/admin/job-center/alert-rules/save',
      '/admin/job-center/alert-rules/delete',
      '/admin/job-center/alert-rules/status',
      '/admin/job-center/alert-events',
      '/admin/job-center/alert-events/retry',
    ]) {
      expect(api).toContain(`'${endpoint}'`);
    }

    expect(api).not.toMatch(/\b(?:id|jobId|agentId|executionId|groupId)\??: number\b/);
    expect(api).toContain('enabled: boolean');
    expect(api).toContain('trustedExecution: boolean');
    expect(api).toContain("export type JobStatus = 'disabled' | 'enabled'");
    expect(api).toContain('export type ExecutionStatus =');
    expect(api).toContain(
      "export type ScheduleType = 'cron' | 'fixed_delay' | 'fixed_interval' | 'none'",
    );
    for (const triggerType of [
      'cron',
      'fixed_interval',
      'fixed_delay',
      'manual',
      'api',
      'parent',
      'retry',
    ]) {
      expect(api).toContain(`| '${triggerType}'`);
    }
    expect(api).not.toContain('fixed_rate');
    expect(api).not.toMatch(/HandlerType[^;]+(?:bean|ai)/s);
  });

  it('gates remote code execution behind a dedicated permission and trusted group', () => {
    const editor = source('../task-center/jobs/editor-drawer.vue');
    const groupEditor = source('../task-center/agents/group-editor-drawer.vue');
    const jobs = source('../task-center/jobs/index.vue');
    const executions = source('../task-center/executions/index.vue');

    expect(editor).toContain('job-center:job:script');
    expect(editor).toContain('item.trustedExecution');
    expect(editor).toContain('scriptHandlerSelected');
    expect(groupEditor).toContain('job-center:job:script');
    expect(groupEditor).toContain('formState.trustedExecution');
    expect(jobs).toContain('!isScriptJob(record) || canManageScripts');
    expect(executions).toContain("record.handlerType === 'http' || canManageScripts.value");
    expect(executions).toContain('v-if="canRetry(record)"');
  });

  it('does not expose a non-functional custom handler name', () => {
    const editor = source('../task-center/jobs/editor-drawer.vue');

    expect(editor).toContain('handlerName: formState.value.handlerType');
    expect(editor).not.toContain('v-model:value="formState.handlerName"');
  });

  it('uses minimal executor group options outside Agent administration', () => {
    const api = source('../../api/job-center/index.ts');
    const jobs = source('../task-center/jobs/index.vue');

    expect(api).toContain("executorGroupOptions: '/admin/job-center/executor-groups/options'");
    expect(jobs).toContain('getExecutorGroupOptionsApi');
    expect(jobs).not.toContain('getExecutorGroupsApi');
  });

  it('keeps existing script settings understandable when permission or trust changes', () => {
    const editor = source('../task-center/jobs/editor-drawer.vue');
    const groupEditor = source('../task-center/agents/group-editor-drawer.vue');

    expect(editor).toContain('scriptPermissionMissing');
    expect(editor).toContain('disabled: !canManageScripts.value');
    expect(editor).toContain('item.id === formState.value.groupId');
    expect(editor).toContain('task-center.executorGroups.untrusted');
    expect(groupEditor).toContain('const canManageScripts = computed');
    expect(groupEditor).toContain('trustedExecutionEnableLocked');
    expect(groupEditor).toContain('trustedExecutionPermissionMissing');
  });

  it('keeps scheduling independent from manual, API and parent triggers', () => {
    const editor = source('../task-center/jobs/editor-drawer.vue');
    const jobs = source('../task-center/jobs/index.vue');

    expect(editor).toContain("triggerType: 'cron'");
    expect(editor).toContain("timezone: 'Asia/Shanghai'");
    expect(editor).toContain('formState.triggerType');
    expect(editor).not.toContain('formState.scheduleType');
    expect(editor).not.toContain('...detail');
    expect(jobs).toContain('record.apiTriggerEnabled');
    expect(jobs).toContain('referenceJobs');
    expect(jobs).not.toContain("record.triggerType === 'api'");
  });

  it('guards every mutating job and agent action with access codes', () => {
    const jobs = source('../task-center/jobs/index.vue');
    const alerts = source('../task-center/alerts/rules-panel.vue');
    const agents = source('../task-center/agents/index.vue');
    const executions = source('../task-center/executions/index.vue');

    for (const code of [
      'job-center:job:add',
      'job-center:job:edit',
      'job-center:job:delete',
      'job-center:job:status',
      'job-center:job:trigger',
      'job-center:job:credential',
    ]) {
      expect(jobs).toContain(`v-access:code="'${code}'"`);
    }
    for (const code of [
      'job-center:agent:credential',
      'job-center:agent:status',
      'job-center:agent:drain',
      'job-center:agent:delete',
    ]) {
      expect(agents).toContain(`v-access:code="'${code}'"`);
    }
    expect(agents).toContain(`v-access:code="'job-center:executor-group:manage'"`);
    expect(agents).toContain('credentialForm.groupId');
    expect(agents).toContain('credentialForm.agentId');
    expect(agents).toContain('credentialForm.name');
    expect(agents).toContain('agentIdPattern');
    expect(agents).toContain('task-center.validation.agentIdFormat');
    expect(agents).toContain('deleteAgentApi(record.id)');
    expect(jobs).toContain(`v-access:code="'job-center:alert:manage'"`);
    expect(alerts).toContain(`v-access:code="'job-center:alert:manage'"`);
    for (const code of ['job-center:execution:cancel', 'job-center:execution:retry']) {
      expect(executions).toContain(`v-access:code="'${code}'"`);
    }

    expect(jobs).toMatch(/v-access:code="'job-center:job:edit'"[\s\S]*?@click="edit\(record\)"/);
    expect(jobs).toMatch(
      /v-access:code="'job-center:job:credential'"[\s\S]*?@click="showApiCredential\(record\)"/,
    );
  });

  it('keeps each alert rule on one channel and validates its receiver kind', () => {
    const api = source('../../api/job-center/index.ts');
    const alerts = source('../task-center/alerts/rules-panel.vue');

    expect(api).toContain("export type AlertChannel = 'email' | 'webhook'");
    expect(api).toContain('channels: [AlertChannel]');
    expect(alerts).toContain('v-model:value="selectedChannel"');
    expect(alerts).toContain('receiverRules');
    expect(alerts).toContain('isValidAlertReceiver');
    expect(alerts).toContain('formState.value.receivers = []');
    expect(alerts).not.toContain('v-model:value="formState.channels"');
  });

  it('describes non-expiring Agent credentials explicitly', () => {
    const agents = source('../task-center/agents/index.vue');

    expect(agents).toContain("$t('task-center.agents.credentialLongLived')");
    expect(agents).not.toContain("credential.expiresAt || '-'");
    for (const locale of ['zh-CN', 'en-US']) {
      const messages = JSON.parse(source(`../../locales/langs/${locale}/task-center.json`));
      expect(messages.agents.credentialLongLived).toBeTruthy();
    }
  });

  it('polls execution logs only while the detail drawer is open and cleans up', () => {
    const detail = source('../task-center/executions/detail-drawer.vue');

    expect(detail).toContain('setInterval');
    expect(detail).toContain('clearInterval');
    expect(detail).toContain('onUnmounted');
    expect(detail).toContain('getExecutionLogsApi');
    expect(detail).toContain('result.hasMore');
    expect(detail).toContain('v-if="errorMessage"');
    expect(detail).toContain('<a-empty');
    expect(detail).toContain('terminalIdlePolls');
    expect(detail).toContain('terminalGracePolls');
    expect(detail).toContain('loadLogs(true)');
    expect(detail).toContain('formattedResult');
    expect(detail).toContain("$t('task-center.executions.result')");
  });

  it('wires alert delivery records, filters, and failed retry permission', () => {
    const api = source('../../api/job-center/index.ts');
    const page = source('../task-center/alerts/index.vue');
    const events = source('../task-center/alerts/events-panel.vue');

    expect(api).toContain("alertEvents: '/admin/job-center/alert-events'");
    expect(api).toContain("alertEventsRetry: '/admin/job-center/alert-events/retry'");
    expect(api).toContain('export async function getAlertEventsApi');
    expect(api).toContain('export async function retryAlertEventApi');
    expect(page).toContain('AlertEventsPanel');
    for (const field of ['ruleId', 'jobId', 'executionId', 'channel', 'status']) {
      expect(events).toContain(`filters.${field}`);
    }
    expect(events).toContain("record.status === 'failed'");
    expect(events).toContain(`v-access:code="'job-center:alert:manage'"`);
    expect(events).toContain('retryAlertEventApi(record.id)');
    expect(events).not.toContain('record.payload');
    expect(events).not.toContain('record.dedupeKey');
  });

  it('uses scoped minimal job options for jobs, executions, and alerts', () => {
    const api = source('../../api/job-center/index.ts');
    expect(api).toContain("jobOptions: '/admin/job-center/jobs/options'");
    expect(api).toContain('export async function getJobOptionsApi');
    for (const page of [
      '../task-center/jobs/index.vue',
      '../task-center/executions/index.vue',
      '../task-center/alerts/index.vue',
    ]) {
      const pageSource = source(page);
      expect(pageSource).toContain('getJobOptionsApi');
    }
  });

  it('ships Chinese and English job-center translations', () => {
    for (const locale of ['zh-CN', 'en-US']) {
      const relativePath = `../../locales/langs/${locale}/task-center.json`;
      expect(existsSync(fileURLToPath(new URL(relativePath, import.meta.url)))).toBe(true);
      const messages = JSON.parse(source(relativePath));
      expect(messages.title).toBeTruthy();
      expect(messages.jobs.title).toBeTruthy();
      expect(messages.agents.title).toBeTruthy();
      expect(messages.alertRules.legacyMultipleChannels).toBeTruthy();
      expect(messages.alertEvents.title).toBeTruthy();
      expect(messages.alertEvents.retryConfirm).toBeTruthy();
      expect(messages.executions.title).toBeTruthy();
      expect(messages.validation.alertEmailReceivers).toBeTruthy();
      expect(messages.validation.alertWebhookReceivers).toBeTruthy();
    }
  });
});
