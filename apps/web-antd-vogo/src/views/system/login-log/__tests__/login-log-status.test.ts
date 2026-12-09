import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

function readSource(path: string) {
  return readFileSync(join(process.cwd(), 'apps/web-antd-vogo/src', path), 'utf8');
}

describe('login log filters', () => {
  it('filters failed logins by the status the server records', () => {
    // 后端登录失败记为 2（login_log.go loginLogStatus），0 会被当成不筛选。
    expect(readSource('views/system/login-log/index.vue')).toMatch(
      /<a-select-option :value="2">\{\{ \$t\('system\.texts\.failed'\) \}\}<\/a-select-option>/,
    );
  });
});
