import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('system role data scope', () => {
  it('exposes department data scope in role edit form', () => {
    const apiSource = readSource('../../api/system/role.ts');
    const editSource = readSource('../system/role/edit.vue');

    expect(apiSource).toContain('dataScope?: number');
    expect(editSource).toContain('dataScope');
    expect(editSource).toContain("$t('system.texts.dataScope')");
    expect(editSource).toContain("$t('system.texts.thisDepartmentAndItsSubdepartments')");
    expect(editSource).toContain("$t('system.texts.selfOnly')");
    expect(editSource).toContain("$t('system.texts.visibleDepartments')");
    expect(editSource).toContain(
      "$t('system.texts.canAdditionallyViewDataFromSelectedDepartmentsAndTheirSubdepartments')",
    );
    expect(apiSource).toContain('deptIds?: string[]');
  });

  it('exposes extra department grants in user edit form', () => {
    const apiSource = readSource('../../api/system/user.ts');
    const editSource = readSource('../system/user/edit.vue');

    expect(apiSource).toContain('deptScopeIds?: string[]');
    expect(editSource).toContain('deptScopeIds');
    expect(editSource).toContain("$t('system.texts.visibleDepartments')");
    expect(editSource).toContain(
      "$t('system.texts.canAdditionallyViewDataFromSelectedDepartmentsAndTheirSubdepartments')",
    );
  });
});
