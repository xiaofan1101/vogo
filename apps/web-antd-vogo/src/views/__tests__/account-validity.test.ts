import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('account validity', () => {
  it('keeps API types, edit controls, list filter, and CSV filters aligned', () => {
    const apiSource = readSource('../../api/system/user.ts');
    const editSource = readSource('../system/user/edit.vue');
    const listSource = readSource('../system/user/index.vue');

    expect(apiSource).toContain('effectiveStatus?: AccountEffectiveStatus');
    expect(apiSource).toContain('validFrom?: string');
    expect(apiSource).toContain('validUntil?: string');
    expect(editSource).toContain("type ValidityMode = 'limited' | 'permanent'");
    expect(editSource).toContain('<a-range-picker');
    expect(editSource).toContain("$t('system.texts.permanent')");
    expect(listSource).toContain("key: 'validity'");
    expect(listSource).toContain('effectiveStatus: searchForm.effectiveStatus');
    expect(listSource).not.toContain("dataIndex: 'effectiveStatus'");
  });
});
