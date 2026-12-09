import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('account validity', () => {
  it('keeps validity controls in the user form and list', () => {
    const apiSource = readSource('../../../../api/system/user.ts');
    const editSource = readSource('../edit.vue');
    const listSource = readSource('../index.vue');

    expect(apiSource).toContain('validFrom?: string');
    expect(apiSource).toContain('validUntil?: string');
    expect(editSource).toContain("type ValidityMode = 'limited' | 'permanent'");
    expect(editSource).toContain('<a-range-picker');
    expect(editSource).toContain("$t('system.texts.permanent')");
    expect(listSource).toContain("key: 'validity'");
  });
});
