import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

const expectations = [
  {
    codes: [
      'tenant:package:edit',
      'tenant:package:delete',
      'tenant:package:status',
      'tenant:package:sync-preview',
      'tenant:package:sync',
    ],
    view: '../package/index.vue',
  },
  {
    codes: ['tenant:edit', 'tenant:status', 'tenant:renew', 'tenant:admin-password:reset'],
    view: '../list/index.vue',
  },
  {
    codes: ['tenant:edit', 'tenant:status'],
    view: '../detail/index.vue',
  },
  {
    codes: [
      'tenant:commerce:order',
      'tenant:commerce:pay',
      'tenant:commerce:invoice',
      'tenant:commerce:contract',
    ],
    view: '../commerce/index.vue',
  },
  {
    codes: ['tenant:backup:export', 'tenant:backup:download', 'tenant:backup:restore'],
    view: '../backup/index.vue',
  },
  {
    codes: ['tenant:commerce:config'],
    view: '../payment-config/index.vue',
  },
];

function readView(view: string) {
  return readFileSync(fileURLToPath(new URL(view, import.meta.url)), 'utf8');
}

describe('saas mutation button permissions', () => {
  for (const item of expectations) {
    it(`${item.view} declares required access codes`, () => {
      const source = readView(item.view);

      for (const code of item.codes) {
        expect(source).toContain(`v-access:code="'${code}'"`);
      }
    });
  }
});
