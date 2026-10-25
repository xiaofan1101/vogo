import { describe, expect, it, vi } from 'vitest';

import { configHint } from '../system/config/config-labels';

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${Object.values(params).join(',')}` : key,
}));

const base = {
  defaultValue: '',
  key: 'x',
  kind: 'string' as const,
  max: 0,
  min: 0,
  options: [],
  remark: '',
};

describe('config hints', () => {
  it('explains each setting with its remark, default value and allowed range', () => {
    expect(
      configHint({
        ...base,
        defaultValue: '5',
        kind: 'number',
        max: 100,
        min: 0,
        remark: '0 表示不锁定',
      }),
    ).toBe('0 表示不锁定；system.texts.configDefault:5；system.texts.configRange:0,100');
    expect(configHint({ ...base, defaultValue: 'true', kind: 'boolean' })).toBe(
      'system.texts.configDefault:system.texts.yes',
    );
    expect(configHint({ ...base, remark: '留空表示不限制' })).toBe('留空表示不限制');
  });
});
