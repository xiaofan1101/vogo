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
});
