import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo');
const source = (path: string) => readFileSync(join(appRoot, path), 'utf8');

describe('job center frontend contract', () => {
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

  it('wires alert delivery records and failed retry permission', () => {
    const api = source('src/api/job-center/index.ts');
    const events = source('src/views/task-center/alerts/events-panel.vue');
    expect(api).toContain("alertEvents: '/admin/job-center/alert-events'");
    expect(api).toContain('retryAlertEventApi');
    expect(events).toContain("record.status === 'failed'");
    expect(events).toContain(`v-access:code="'job-center:alert:manage'"`);
    expect(events).not.toContain('record.payload');
    expect(events).toContain('loadAllRules');
  });
});
