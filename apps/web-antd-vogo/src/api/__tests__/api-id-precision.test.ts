import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(resolve(import.meta.dirname, relativePath), 'utf8');
}

describe('admin api id precision', () => {
  it('keeps backend snowflake ids as strings in frontend contracts', () => {
    const apiFiles = [
      '../cms/cms.ts',
      '../job-center/index.ts',
      '../member/member.ts',
      '../monitor/online.ts',
      '../platform/commerce.ts',
      '../system/attachment.ts',
      '../system/config.ts',
      '../system/cron.ts',
      '../system/dept.ts',
      '../system/dict-data.ts',
      '../system/dict-type.ts',
      '../system/login-log.ts',
      '../system/menu.ts',
      '../notification-center/notice.ts',
      '../system/oper-log.ts',
      '../system/post.ts',
      '../system/role.ts',
      '../system/user.ts',
      '../tenant/tenant.ts',
      '../../../../portal/src/api.ts',
    ];

    const forbidden = [
      /\bid\??: number\b/,
      /\b[a-zA-Z]*Id\??: number\b/,
      /\bids: number\[\]/,
      /\b[a-zA-Z]*Ids\??: number\[\]/,
      /\(id: number\b/,
      /\(ids: number\[\]/,
      /\([a-zA-Z]*Id: number\b/,
    ];

    for (const file of apiFiles) {
      const source = readSource(file);
      for (const pattern of forbidden) {
        expect(source, `${file} contains ${pattern}`).not.toMatch(pattern);
      }
    }
  });
});
