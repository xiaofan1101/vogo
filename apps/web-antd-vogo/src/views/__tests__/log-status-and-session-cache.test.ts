import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

function readSource(path: string) {
  return readFileSync(join(process.cwd(), 'apps/web-antd-vogo/src', path), 'utf8');
}

describe('log filters and session caches', () => {
  it('filters failed logins by the status the server records', () => {
    // 后端登录失败记为 2（login_log.go loginLogStatus），0 会被当成不筛选。
    expect(readSource('views/system/login-log/index.vue')).toMatch(
      /<a-select-option :value="2">\{\{ \$t\('system\.texts\.failed'\) \}\}<\/a-select-option>/,
    );
  });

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
