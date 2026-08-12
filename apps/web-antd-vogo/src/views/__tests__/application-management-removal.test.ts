import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(resolve(__dirname, relativePath), 'utf8');
}

describe('application management removal', () => {
  it('removes the dedicated page, API, and route', () => {
    expect(existsSync(resolve(__dirname, '../../api/system/app.ts'))).toBe(false);
    expect(existsSync(resolve(__dirname, '../system/app/index.vue'))).toBe(false);

    const systemRoute = readSource('../../router/routes/modules/system.ts');
    expect(systemRoute).not.toMatch(/\bAppManagement\b/);
    expect(systemRoute).not.toMatch(/path:\s*["']\/system\/app["']/);
    expect(systemRoute).not.toContain('#/views/system/app/index.vue');
  });

  it('removes the application quota from tenant management', () => {
    const sources = [
      readSource('../../api/tenant/package.ts'),
      readSource('../tenant/detail/index.vue'),
      readSource('../tenant/list/edit.vue'),
      readSource('../tenant/package/edit.vue'),
      readSource('../tenant/package/index.vue'),
    ];

    for (const source of sources) {
      expect(source).not.toMatch(/maxApps|max_apps|最大应用数/);
    }
  });
});
