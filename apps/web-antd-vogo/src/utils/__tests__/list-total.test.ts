import { describe, expect, it, vi } from 'vitest';

import { listTotalText } from '../list-total';

vi.mock('#/locales', () => ({
  $t: (key: string, params?: Record<string, unknown>) => `${key}:${JSON.stringify(params ?? {})}`,
}));

// 大表列表的总数后端只数到 10000 条：超过时分页左侧显示「10000+」和缩小范围的提示，没超过时照旧显示页面自己的总数文字。
describe('listTotalText', () => {
  it('shows the capped hint when the backend stopped counting at the cap', () => {
    expect(listTotalText(10_000, true, (total) => `共 ${total} 条`)).toBe(
      'page.list.totalCapped:{"total":10000}',
    );
  });

  it('keeps the page text for an exact total', () => {
    expect(listTotalText(42, false, (total) => `共 ${total} 条`)).toBe('共 42 条');
  });

  it('shows nothing for an exact total when the page has no total text', () => {
    expect(listTotalText(42, false)).toBe('');
  });
});
