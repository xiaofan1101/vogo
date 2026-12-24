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
      '!['.repeat(limit / 2),
      `${'|'.repeat(limit / 2)}\n${'|-'.repeat(limit / 4)}`,
      `${'|a'.repeat(30)}\n${'|-'.repeat(30)}\n${'|\n'.repeat(limit / 3)}`,
      '> '.repeat(limit / 2),
      '>\n'.repeat(limit / 2),
      ...['"', "'", '`', '/*', '<!--', '--', '#', 'a', ' -', '"\\'].flatMap(
        (piece) =>
          ['js', 'sql', 'html', 'bash'].map(
            (language) =>
              `\`\`\`${language}\n${piece.repeat(Math.floor(limit / piece.length))}\n\`\`\``,
          ),
      ),
    ]) {
      const started = performance.now();
      renderSafeMarkdown(input, { document: true });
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

  it('renders tables with alignment and keeps cell content escaped', () => {
    const html = renderSafeMarkdown(
      '| 名称 | 数量 |\n| :--- | ---: |\n| `a\\|b` | 1 |\n| <b> |\n\n正文 | 不是表格',
    );
    expect(html).toContain('<th>名称</th><th style="text-align:end">数量</th>');
    expect(html).toContain('<td><code>a|b</code></td>');
    // 缺的格子补空，内容照样转义。
    expect(html).toContain('<tr><td>&lt;b&gt;</td><td colspan="1"></td></tr>');
    expect(html).toContain('<p>正文 | 不是表格</p>');
  });

  it('loads images only from https and site paths', () => {
    expect(renderSafeMarkdown('![图](/site/a.webp)')).toContain(
      '<img alt="图" loading="lazy" src="/site/a.webp">',
    );
    for (const src of [
      'javascript:alert(1)',
      'data:text/html,x',
      '//evil.example/a.png',
      'http://a.example/a.png',
    ]) {
      expect(renderSafeMarkdown(`![x](${src})`)).not.toContain('<img');
    }
    expect(
      renderSafeMarkdown('![" onerror="x](https://a.example/a.png)'),
    ).not.toContain('" onerror="');
  });

  it('keeps code and images inside link text', () => {
    expect(renderSafeMarkdown('[`config`](/docs/a)')).toBe(
      '<p><a href="/docs/a"><code>config</code></a></p>',
    );
    expect(renderSafeMarkdown('[![图](/site/a.webp)](/docs/a)')).toBe(
      '<p><a href="/docs/a"><img alt="图" loading="lazy" src="/site/a.webp"></a></p>',
    );
  });

  it('never lets nested syntax or placeholder characters reach an attribute', () => {
    for (const source of [
      '[x](https://a/![ onmouseover=alert(1) y](https://b))',
      '[x](https://a/`" onclick=alert(1) `)',
      '![`" onerror=alert(1) x`](https://a/a.png)',
      '![\uE0000\uE000](https://a/\uE0000\uE000) `" onerror=alert(1) `',
      '[`" onclick=alert(1) `](https://a/`" onclick=alert(1) `)',
    ]) {
      const html = renderSafeMarkdown(source, { document: true });
      expect(html).not.toContain('\uE000');
      const host = document.createElement('div');
      host.innerHTML = html;
      const attributes = [...host.querySelectorAll('*')].flatMap((element) =>
        element.getAttributeNames(),
      );
      expect(attributes.filter((name) => name.startsWith('on'))).toEqual([]);
    }
  });

  it('joins quote lines and turns marked quotes into alerts', () => {
    expect(renderSafeMarkdown('> 一\n> 二')).toBe(
      '<blockquote>一<br>二</blockquote>',
    );
    expect(renderSafeMarkdown('> [!TIP] 小贴士\n> 正文')).toBe(
      '<blockquote class="markdown-alert" data-alert="tip"><strong>小贴士</strong><p>正文</p></blockquote>',
    );
    expect(renderSafeMarkdown('---')).toBe('<hr>');
  });

  it('adds anchors and code colors only for documents', () => {
    const source =
      '## 快速 开始\n## 快速 开始\n```bash\nnode -v # 版本\n```\n```unknown\n<b>\n```';
    const html = renderSafeMarkdown(source, { document: true });
    expect(html).toContain('<h2 id="h-快速-开始">');
    expect(html).toContain('<h2 id="h-快速-开始-1">');
    expect(html).toContain('<pre data-language="bash">');
    expect(html).toContain(
      '<span class="tok-function">node</span> <span class="tok-property">-v</span> <span class="tok-comment"># 版本</span>',
    );
    expect(html).toContain('<code class="language-unknown">&lt;b&gt;</code>');
    expect(renderSafeMarkdown(source)).not.toMatch(/id=|tok-/);
    // 路径里的词不是关键字；配置项的名称即使是关键字也按名称着色。
    expect(
      renderSafeMarkdown('```bash\npsql -f sql/public.sql\n```', {
        document: true,
      }),
    ).toContain('</span> sql/public.sql</code>');
    expect(
      renderSafeMarkdown('```yaml\ndefault: 1\n```', { document: true }),
    ).toContain('<span class="tok-property">default</span>');
  });
});
