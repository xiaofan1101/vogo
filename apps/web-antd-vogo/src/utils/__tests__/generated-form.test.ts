import { describe, expect, it } from 'vitest';

import { decimalText, generatedFieldRule, parseJsonField } from '../generated-form';

describe('generated editors', () => {
  it.each([
    ['phone', '13912345678', '12345678901'],
    ['email', 'first.last@host.test', 'a@@test.com'],
    ['ip', '192.0.2.1', '256.0.0.1'],
    ['ip', '2001:db8::1', '1::2::3'],
    ['idCard', '12345678901234567X', '12345678901234567J'],
    ['idCard', '123456789012345', '12345678901234'],
    ['num', '9007199254740993', '0'],
    ['amount', '10.00', '10.012'],
    ['amount', '10.1200', '10.0120'],
    ['amount', '0', '-1'],
    ['json', '[false,{"count":0}]', '{'],
    ['color', '#A1b2C3', '#000'],
  ] as const)('validates %s and leaves required checks to the field', async (role, good, bad) => {
    const rule = generatedFieldRule(role, 'invalid');
    await expect(rule.validator({}, good)).resolves.toBeUndefined();
    await expect(rule.validator({}, '')).resolves.toBeUndefined();
    await expect(rule.validator({}, bad)).rejects.toThrow('invalid');
  });

  it.each(['{"qty":9007199254740993}', '[1e400]', '[1.000000000000000001]', '[1e-400]'])(
    'rejects lossy JSON %s',
    async (text) => {
      await expect(generatedFieldRule('json', 'invalid').validator({}, text)).rejects.toThrow(
        'invalid',
      );
      expect(() => parseJsonField(text)).toThrow(RangeError);
    },
  );

  it('limits serialized JSON by UTF-8 bytes, ignoring formatting whitespace', async () => {
    const rule = generatedFieldRule('json', 'limit');
    await expect(
      rule.validator({}, JSON.stringify('a'.repeat(102_398)) + ' '.repeat(100)),
    ).resolves.toBeUndefined();
    await expect(rule.validator({}, JSON.stringify('a'.repeat(102_399)))).rejects.toThrow('limit');
    await expect(rule.validator({}, JSON.stringify('𠮷'.repeat(25_600)))).rejects.toThrow('limit');
  });

  it('keeps large decimal strings and JSON primitives intact', () => {
    expect(decimalText('9007199254740993.30', 4)).toBe('9007199254740993.3000');
    expect(decimalText('0', 0)).toBe('0');
    expect(decimalText(undefined, 4)).toBe('');
    expect(parseJsonField('false')).toBe(false);
    expect(parseJsonField('"ok"')).toBe('ok');
    expect(parseJsonField('null')).toBeNull();
    expect(parseJsonField('')).toBeNull();
    expect(() => parseJsonField('[')).toThrow(SyntaxError);
  });
});
