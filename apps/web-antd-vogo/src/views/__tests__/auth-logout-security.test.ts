import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

describe('logout security contract', () => {
  it('does not hide server-side session revocation failures', () => {
    const source = readFileSync(
      join(process.cwd(), 'apps/web-antd-vogo/src/store/auth.ts'),
      'utf8',
    );
    const logout = source.match(
      /async function logout[\s\S]*?\n  async function fetchUserInfo/,
    )?.[0];

    expect(logout).toBeTruthy();
    expect(logout).toContain('await logoutApi();');
    expect(logout).not.toContain('catch');
    expect(logout?.indexOf('await logoutApi();')).toBeLessThan(
      logout?.indexOf('resetAllStores();') ?? -1,
    );
  });
});
