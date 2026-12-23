import { describe, expect, it } from 'vitest';

const sources = import.meta.glob<string>('../../{views,components}/**/*.vue', {
  eager: true,
  import: 'default',
  query: '?raw',
});

/** 开始标签，属性值里可以有 `>`。 */
const SELECT_TAG = /<a-select\b(?!-)(?:[^>"]|"[^"]*")*>/g;

// ant-design-vue 默认拿输入的文字和选项的值比较：选项显示名称、值是编号时，按名称搜不到。
describe('searchable selects', () => {
  it('declare how the typed text is matched', () => {
    const missing: string[] = [];
    for (const [path, source] of Object.entries(sources)) {
      for (const [tag] of source.matchAll(SELECT_TAG)) {
        const searchable = /\sshow-search\b|mode="multiple"/.test(tag);
        if (searchable && !/option-filter-prop=|filter-option|@search=/.test(tag)) {
          missing.push(`${path}: ${tag.replaceAll(/\s+/g, ' ').slice(0, 120)}`);
        }
      }
    }
    expect(missing).toEqual([]);
  });
});
