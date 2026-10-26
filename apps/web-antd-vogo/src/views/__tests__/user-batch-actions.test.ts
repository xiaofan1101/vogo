import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function readSource(relativePath: string) {
  return readFileSync(fileURLToPath(new URL(relativePath, import.meta.url)), 'utf8');
}

describe('user batch actions', () => {
  it('moves, grants a role to and resets passwords for the selected accounts', () => {
    const apiSource = readSource('../../api/system/user.ts');
    const actionsSource = readSource('../system/user/batch-actions.vue');
    const listSource = readSource('../system/user/index.vue');

    expect(apiSource).toContain("requestClient.post('/admin/user/dept', { deptId, ids })");
    expect(apiSource).toContain(
      "requestClient.post('/admin/user/reset-password', { ids, password })",
    );
    expect(actionsSource).toContain('setUserDeptApi(props.selectedIds, deptId.value)');
    expect(actionsSource).toContain('addRoleMembersApi(roleId.value, props.selectedIds)');
    expect(actionsSource).toContain('resetUserPasswordApi(props.selectedIds, password.value)');
    expect(actionsSource).toContain("hasAccessByCodes(['system:user:resetPwd'])");
    expect(actionsSource).toContain("hasAccessByCodes(['system:role:edit'])");
    expect(listSource).toContain('<UserBatchActions');
    expect(listSource).toContain(
      'resetUserPasswordApi([resetTarget.value.id], resetPassword.value)',
    );
  });
});
