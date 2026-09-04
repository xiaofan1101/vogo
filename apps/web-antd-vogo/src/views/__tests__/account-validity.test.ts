import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('account validity', () => {
  it('keeps validity controls without exposing a duplicate effective status', () => {
    const apiSource = readSource('../../api/system/user.ts');
    const editSource = readSource('../system/user/edit.vue');
    const listSource = readSource('../system/user/index.vue');
    const enUSSource = readSource('../../locales/langs/en-US/system.json');
    const zhCNSource = readSource('../../locales/langs/zh-CN/system.json');

    expect(apiSource).not.toContain('AccountEffectiveStatus');
    expect(apiSource).not.toContain('effectiveStatus');
    expect(apiSource).toContain('validFrom?: string');
    expect(apiSource).toContain('validUntil?: string');
    expect(editSource).toContain("type ValidityMode = 'limited' | 'permanent'");
    expect(editSource).toContain('<a-range-picker');
    expect(editSource).toContain("$t('system.texts.permanent')");
    expect(listSource).toContain("key: 'validity'");
    expect(listSource).not.toContain('effectiveStatus');
    expect(enUSSource).not.toContain('"effectiveStatus"');
    expect(zhCNSource).not.toContain('"effectiveStatus"');
  });
});
