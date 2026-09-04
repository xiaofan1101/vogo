import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

function sourceUrl(relativePath: string) {
  return fileURLToPath(new URL(relativePath, import.meta.url));
}

function readSource(relativePath: string) {
  return readFileSync(sourceUrl(relativePath), 'utf8');
}

describe('user account lock integration', () => {
  it('keeps lock state and unlock action inside user management', () => {
    const apiSource = readSource('../../api/system/user.ts');
    const pageSource = readSource('../system/user/index.vue');
    const routeSource = readSource('../../router/routes/modules/system.ts');

    expect(apiSource).toContain('lockedUntil?: string');
    expect(apiSource).toContain("'/admin/user/lock'");
    expect(apiSource).toContain("'/admin/user/unlock'");
    expect(pageSource).toContain("dataIndex: 'lockedUntil'");
    expect(pageSource).not.toContain("dataIndex: 'effectiveStatus'");
    expect(pageSource).toContain('<a-space v-if="record.isLocked"');
    expect(pageSource).toContain('<span v-else>—</span>');
    expect(pageSource).toContain('lockUserApi');
    expect(pageSource).toContain("'system:user:lock'");
    expect(pageSource).toContain('handleLockSubmit');
    expect(pageSource).toContain('unlockUserApi');
    expect(pageSource).toContain("'system:user:unlock'");
    expect(routeSource).not.toContain('AccountLockManagement');
    expect(routeSource).not.toContain('/system/account-lock');
    expect(existsSync(sourceUrl('../system/account-lock/index.vue'))).toBe(false);
    expect(existsSync(sourceUrl('../../api/system/account-lock.ts'))).toBe(false);
  });
});
