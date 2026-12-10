import { describe, expect, it } from 'vitest';

import { renderSafeMarkdown } from '../safe-markdown';

describe('safe Markdown rendering', () => {
  it('escapes raw HTML and drops unsafe link targets', () => {
    const html = renderSafeMarkdown(
      '# Title\n<script>alert(1)</script>\n[bad](javascript:alert(1)) [safe](https://example.com)',
    );

    expect(html).toContain('<h1>Title</h1>');
    expect(html).toContain('&lt;script&gt;');
    expect(html).not.toContain('<script>');
    expect(html).not.toContain('javascript:');
    expect(html).toContain('href="https://example.com"');
    expect(html).toContain('rel="noopener noreferrer"');
  });

  it('renders lists, code and basic emphasis without event attributes', () => {
    const html = renderSafeMarkdown(
      '- **one**\n- `two`\n\n```html\n<img src=x onerror=alert(1)>\n```',
    );

    expect(html).toContain('<ul>');
    expect(html).toContain('<strong>one</strong>');
    expect(html).toContain('<code>two</code>');
    expect(html).toContain('&lt;img src=x onerror=alert(1)&gt;');
    expect(html).not.toContain('<img');
  });

  // 正文最多 20 万字符，后台预览和官网每次打开都在浏览器主线程渲染：任何输入都必须线性时间完成。
  it('renders pathological input of the maximum length in linear time', () => {
    const limit = 200_000;
    // 标题、列表的前缀后接大段空白再接 U+2028：拆行不认这个分隔符，`.` 也不匹配它，重叠的空白和正文会反复回溯。
    const blockPrefixes = ['#', '###### ', '-', '* ', '+', '1.', '12)', '  - '];
    for (const input of [
      ...blockPrefixes.map(
        (prefix) => `${prefix}${' '.repeat(limit - prefix.length - 1)}\u2028`,
      ),
      ...blockPrefixes.map(
        (prefix) => `${prefix}${'\t'.repeat(limit - prefix.length - 1)}\u2029`,
      ),
      '['.repeat(limit),
      `\`\`\`${' '.repeat(limit - 4)}!`,
      `[a](${'('.repeat(limit - 4)}`,
      '[a]('.repeat(limit / 4),
    ]) {
      const started = performance.now();
      renderSafeMarkdown(input);
      expect(performance.now() - started).toBeLessThan(1000);
    }
  });

  it('keeps site paths as links but not protocol-relative addresses', () => {
    expect(renderSafeMarkdown('[docs](/docs/start)')).toContain(
      'href="/docs/start"',
    );
    for (const href of ['//evil.example', String.raw`/\evil.example`]) {
      expect(renderSafeMarkdown(`[x](${href})`)).not.toContain('href=');
    }
  });

  it('treats Unicode line separators as line breaks', () => {
    const html = renderSafeMarkdown('# 标题\u2028- 列表项\u20291. 第一项');
    expect(html).toContain('<h1>标题</h1>');
    expect(html).toContain('<ul><li>列表项</li></ul>');
    expect(html).toContain('<ol><li>第一项</li></ol>');
  });

  // 编辑器把预览和原文对齐滚动时，需要知道每块内容从原文第几行开始（从 0 数）。
  it('marks where each block starts in the source when asked', () => {
    const source =
      '# 标题\n\n第一段\n续行\n\n1. 一\n2. 二\n\n> 引用\n```\ncode\n```';
    const html = renderSafeMarkdown(source, { sourceLines: true });

    expect(html).toContain('<h1 data-source-line="0">标题</h1>');
    expect(html).toContain('<p data-source-line="2">第一段<br>续行</p>');
    expect(html).toContain(
      '<ol data-source-line="5"><li data-source-line="5">一</li><li data-source-line="6">二</li></ol>',
    );
    expect(html).toContain(
      '<blockquote data-source-line="8">引用</blockquote>',
    );
    expect(html).toContain('<pre data-source-line="9"><code>code</code></pre>');
    expect(renderSafeMarkdown(source)).not.toContain('data-source-line');
  });
});
