import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('online user list contract', () => {
  it('unwraps the backend list response before rendering the table', () => {
    const apiSource = readSource('../../api/monitor/online.ts');
    const pageSource = readSource('../monitor/online/index.vue');

    expect(apiSource).toContain('export interface ListResult');
    expect(apiSource).toContain('requestClient.get<OnlineApi.ListResult>');
    expect(pageSource).toContain('const result = await getOnlineListApi()');
    expect(pageSource).toContain('dataSource.value = result.items');
  });
});
