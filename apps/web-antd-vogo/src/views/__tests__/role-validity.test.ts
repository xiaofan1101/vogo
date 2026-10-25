import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('role validity', () => {
  it('keeps validity controls without exposing a duplicate effective status', () => {
    const apiSource = readSource('../../api/system/role.ts');
    const editSource = readSource('../system/role/edit.vue');
    const listSource = readSource('../system/role/index.vue');

    expect(apiSource).not.toContain('RoleEffectiveStatus');
    expect(apiSource).not.toContain('effectiveStatus');
    expect(apiSource).toContain('validFrom?: string');
    expect(apiSource).toContain('validUntil?: string');
    // 角色资料与权限只通过权限工作区保存。
    expect(apiSource).toContain("'/admin/role/permissions'");
    expect(apiSource).not.toContain("'/admin/role/edit'");
    expect(editSource).toContain("type ValidityMode = 'limited' | 'permanent'");
    expect(editSource).toContain('<a-range-picker');
    expect(editSource).toContain("$t('system.texts.permanent')");
    expect(listSource).toContain("key: 'validity'");
    expect(listSource).not.toContain('effectiveStatus');
  });

  it('protects built-in roles and the platform super administrator in the UI contract', () => {
    const apiSource = readSource('../../api/system/role.ts');
    const roleEditSource = readSource('../system/role/edit.vue');
    const roleListSource = readSource('../system/role/index.vue');
    const userApiSource = readSource('../../api/system/user.ts');
    const userEditSource = readSource('../system/user/edit.vue');
    const userListSource = readSource('../system/user/index.vue');

    expect(apiSource).toContain('isBuiltin: boolean');
    expect(roleEditSource).toContain(':disabled="workspace.role.isBuiltin"');
    expect(roleEditSource).toContain("workspace.value?.role.code === 'superadmin'");
    expect(roleListSource).toContain("$t('system.texts.builtInRole')");
    expect(roleListSource).toContain(':disabled="record.isBuiltin"');
    expect(roleEditSource).toContain(
      'const lifecycleLocked = computed(() => Boolean(workspace.value?.role.isBuiltin));',
    );
    expect(roleEditSource).toContain(':disabled="lifecycleLocked"');
    expect(roleListSource).toContain('v-if="!record.isBuiltin"');
    expect(userApiSource).toContain('isPlatformSuperAdmin: boolean');
    expect(userEditSource).toContain('isPlatformSuperAdmin');
    expect(userListSource).toContain('isUserOperationLocked(record, operationContext)');
  });
});
