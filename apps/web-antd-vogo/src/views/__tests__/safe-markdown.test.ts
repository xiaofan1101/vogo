import { renderSafeMarkdown } from '@vben/utils';

import { describe, expect, it } from 'vitest';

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
    for (const input of [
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
    expect(renderSafeMarkdown('[docs](/docs/start)')).toContain('href="/docs/start"');
    for (const href of ['//evil.example', '/\\evil.example']) {
      expect(renderSafeMarkdown(`[x](${href})`)).not.toContain('href=');
    }
  });
});
