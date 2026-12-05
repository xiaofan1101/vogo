import { describe, expect, it } from 'vitest';

import {
  allowlistIncludes,
  entryErrors,
  parseAllowlist,
  serializeAllowlist,
} from '../system/config/ip-allowlist';

describe('admin sign-in IP allowlist entries', () => {
  it('splits the saved value into entries with notes and joins them back', () => {
    const entries = parseAllowlist(
      '203.0.113.0/24 # 上海办公室\n\n  198.51.100.7  \n2001:db8::/32#VPN # 出口',
    );

    expect(entries).toEqual([
      { address: '203.0.113.0/24', note: '上海办公室' },
      { address: '198.51.100.7', note: '' },
      { address: '2001:db8::/32', note: 'VPN # 出口' },
    ]);
    expect(serializeAllowlist([...entries, { address: ' ', note: '' }])).toBe(
      '203.0.113.0/24 # 上海办公室\n198.51.100.7\n2001:db8::/32 # VPN # 出口',
    );
  });

  it('reports the same problems as the server for each entry', () => {
    const errors = entryErrors([
      { address: '203.0.113.0/24', note: '' },
      { address: '10.0.0.300', note: '' },
      { address: '', note: '只有备注' },
      { address: '203.0.113.9/24', note: '同一个网段' },
      { address: '198.51.100.7', note: '备'.repeat(51) },
      { address: '', note: '' },
      { address: '::ffff:203.0.113.1/120', note: 'IPv4 映射写法' },
      { address: '2001:DB8::1/129', note: '' },
    ]);

    expect(errors).toEqual([
      undefined,
      { code: 'invalidAddress' },
      { code: 'missingAddress' },
      { code: 'duplicate', line: 1 },
      { code: 'noteTooLong' },
      undefined,
      { code: 'duplicate', line: 1 },
      { code: 'invalidAddress' },
    ]);
  });

  it('accepts the address forms the server accepts and rejects the rest', () => {
    const valid = [
      '192.0.2.1',
      '0.0.0.0/0',
      '2001:db8::1',
      '2001:db8::/32',
      '::/0',
      '::ffff:198.51.100.1',
    ];
    const invalid = [
      '192.0.2',
      '192.0.2.01',
      '192.0.2.1/33',
      '192.0.2.1/',
      '2001:db8:::1',
      'host.example.com',
      '1.2.3.4 5',
    ];

    expect(entryErrors(valid.map((address) => ({ address, note: '' })))).toEqual(
      valid.map(() => undefined),
    );
    expect(entryErrors(invalid.map((address) => ({ address, note: '' })))).toEqual(
      invalid.map(() => ({ code: 'invalidAddress' })),
    );
  });

  it('tells whether an address is covered by the list', () => {
    const entries = parseAllowlist('203.0.113.0/24\n2001:db8::/32\nnot-an-ip');

    expect(allowlistIncludes(entries, '203.0.113.200')).toBe(true);
    expect(allowlistIncludes(entries, '::ffff:203.0.113.5')).toBe(true);
    expect(allowlistIncludes(entries, '2001:db8:1::5')).toBe(true);
    expect(allowlistIncludes(entries, '198.51.100.7')).toBe(false);
    expect(allowlistIncludes(entries, '')).toBe(false);
  });
});
