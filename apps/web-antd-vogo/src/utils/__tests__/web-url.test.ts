import { describe, expect, it } from 'vitest';

import { isWebUrl } from '../web-url';

describe('isWebUrl', () => {
  it('accepts absolute http and https addresses', () => {
    expect(isWebUrl('https://files.example.com/contract.pdf')).toBe(true);
    expect(isWebUrl('http://files.example.com/invoice.pdf')).toBe(true);
  });

  it('rejects script, data and protocol-relative addresses', () => {
    for (const value of [
      'javascript:alert(1)',
      'data:text/html,x',
      '//evil.example.com/x',
      '',
      undefined,
    ]) {
      expect(isWebUrl(value)).toBe(false);
    }
  });
});
