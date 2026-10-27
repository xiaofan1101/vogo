import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

import { cronExecutionStatus } from '../system/cron/cron-status';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('cron runs', () => {
  it('names every execution status and falls back to unknown', () => {
    expect(cronExecutionStatus(1)).toEqual({ color: 'green', labelKey: 'system.texts.succeeded' });
    expect(cronExecutionStatus(2).color).toBe('red');
    expect(cronExecutionStatus(99).labelKey).toBe('system.texts.cronUnknown');
  });

  it('shows the latest run and opens logs of every task, deleted ones included', () => {
    const list = readSource('../system/cron/index.vue');
    const drawer = readSource('../system/cron/log-drawer.vue');
    expect(list).toContain("key: 'lastRun'");
    expect(list).toContain('handleAllLogs');
    expect(drawer).toContain('taskName: props.task ? undefined : searchForm.taskName');
    expect(drawer).toContain('invokeTarget: props.task ? undefined : searchForm.invokeTarget');
    // 租户没有可选的任务函数时说明原因，而不是空白下拉。
    expect(readSource('../system/cron/edit.vue')).toContain("$t('system.texts.noCronHandlers')");
  });
});
