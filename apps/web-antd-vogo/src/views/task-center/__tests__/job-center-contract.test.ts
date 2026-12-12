import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const appRoot = join(process.cwd(), 'apps/web-antd-vogo');
const source = (path: string) => readFileSync(join(appRoot, path), 'utf8');

describe('job center frontend contract', () => {
  it('guards every mutating Task Center action with access codes', () => {
    const jobs = source('src/views/task-center/jobs/index.vue');
    const alerts = source('src/views/task-center/alerts/rules-panel.vue');
    const executions = source('src/views/task-center/executions/index.vue');
    for (const code of [
      'job-center:job:add',
      'job-center:job:edit',
      'job-center:job:delete',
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
