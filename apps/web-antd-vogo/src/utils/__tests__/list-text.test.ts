import { describe, expect, it, vi } from 'vitest';

const separators: Record<string, string> = { 'en-US': ', ', 'zh-CN': '、' };
let locale = 'zh-CN';

vi.mock('#/locales', () => ({
  $t: (key: string) => (key === 'core.list.separator' ? separators[locale] : key),
}));

const { joinList } = await import('../list-text');

describe('joinList', () => {
  it('joins items with the separator of the interface language', () => {
    locale = 'zh-CN';
    expect(joinList(['甲', '乙'])).toBe('甲、乙');
    locale = 'en-US';
    expect(joinList(['Sales', 'Support'])).toBe('Sales, Support');
    expect(joinList([])).toBe('');
  });
});
