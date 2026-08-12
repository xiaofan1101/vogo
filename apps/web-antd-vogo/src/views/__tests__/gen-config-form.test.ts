import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(
    join(process.cwd(), 'apps/web-antd-vogo/src/views/__tests__', relativePath),
    'utf8',
  );
}

describe('gen config form', () => {
  it('left-aligns basic form labels and uses a menu tree selector for parent menu', () => {
    const source = readSource('../dev/gen/config.vue');
    const parentMenuFormItem = source.match(
      /<a-form-item :label="\$t\('dev\.texts\.parentMenu'\)">[\s\S]*?<\/a-form-item>/,
    )?.[0];

    expect(source).toContain('label-align="left"');
    expect(source).toContain('getMenuListApi');
    expect(source).toContain('findFirstMenuId');
    expect(source).toContain('IconPicker');
    expect(source).toContain('v-model="formData.options.menu!.icon"');
    expect(parentMenuFormItem).toContain('<a-tree-select');
    expect(parentMenuFormItem).toContain('v-model:value="formData.options.menu!.pid"');
    expect(source).not.toContain('dev.texts.topLevelMenu');
    expect(parentMenuFormItem).not.toContain('tree-default-expand-all');
    expect(parentMenuFormItem).not.toContain('<a-input-number');
  });
});
