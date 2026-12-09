import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

function readSource(path: string) {
  return readFileSync(join(process.cwd(), 'apps/web-antd-vogo/src', path), 'utf8');
}
describe('session caches', () => {
  it('forgets the previous account’s dictionary options on logout and login', () => {
    const source = readSource('store/auth.ts');
    const logout = source.match(
      /async function logout[\s\S]*?\n  async function fetchUserInfo/,
    )?.[0];
    const login = source.match(/async function authLogin[\s\S]*?\n  async function /)?.[0];
    expect(logout).toContain('invalidateDictOptions()');
    expect(login).toContain('invalidateDictOptions()');
  });
});
