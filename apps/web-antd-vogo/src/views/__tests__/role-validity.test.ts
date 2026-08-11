import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('role validity', () => {
  it('keeps API types, edit controls, and list filters aligned with account validity', () => {
    const apiSource = readSource('../../api/system/role.ts');
    const editSource = readSource('../system/role/edit.vue');
    const listSource = readSource('../system/role/index.vue');

    expect(apiSource).toContain('effectiveStatus?: RoleEffectiveStatus');
    expect(apiSource).toContain('validFrom?: string');
    expect(apiSource).toContain('validUntil?: string');
    expect(apiSource).toContain('return response.menuIds;');
    expect(editSource).toContain("type ValidityMode = 'limited' | 'permanent'");
    expect(editSource).toContain('<a-range-picker');
    expect(editSource).toContain('永久有效');
    expect(listSource).toContain("dataIndex: 'effectiveStatus'");
    expect(listSource).toContain("key: 'validity'");
    expect(listSource).toContain('effectiveStatus: searchForm.effectiveStatus');
  });
});
