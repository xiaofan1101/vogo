import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('dictionary data layout', () => {
  it('keeps drawer table columns readable at desktop and narrow widths', () => {
    const source = readSource('../system/dict/data.vue');

    expect(source).toContain('width="min(1100px, 96vw)"');
    expect(source).toMatch(
      /\{\s*dataIndex: ['"]label['"],\s*ellipsis: true,\s*title: \$t\(['"]system\.texts\.dictionaryLabel['"]\),\s*width: 160\s*\}/,
    );
    expect(source).toMatch(
      /\{\s*dataIndex: ['"]value['"],\s*ellipsis: true,\s*title: \$t\(['"]system\.texts\.dictionaryValue['"]\),\s*width: 160\s*\}/,
    );
    expect(source).toContain(':scroll="{ x: \'max-content\' }"');
    expect(source).toMatch(/class="dict-data-search(?:\s[^"]*)?"/);
    expect(source).toContain('<ListPageToolbar');
  });

  it('uses a responsive edit form instead of fixed label columns', () => {
    const source = readSource('../system/dict/data-edit.vue');

    expect(source).toContain(':width="600"');
    expect(source).toContain(':label-col="{ sm: { span: 5 }, xs: { span: 24 } }"');
    expect(source).toContain(':wrapper-col="{ sm: { span: 19 }, xs: { span: 24 } }"');
  });
});
