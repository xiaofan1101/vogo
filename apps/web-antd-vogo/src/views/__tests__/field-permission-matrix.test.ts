import { describe, expect, it } from 'vitest';

import {
  getFieldPermissionMode,
  materializeFieldPermissions,
  setFieldPermissionMode,
} from '../system/role/field-permission-matrix';

const field = {
  code: 'email',
  defaultMode: 'hidden' as const,
  name: 'Email',
  sensitive: true,
};

describe('field permission matrix', () => {
  it('uses catalog defaults and only recognizes explicit mode codes', () => {
    expect(getFieldPermissionMode([], 'system:user', field)).toBe('hidden');
    expect(getFieldPermissionMode(['system:user:email'], 'system:user', field)).toBe('hidden');
    expect(getFieldPermissionMode(['system:user.email:editable'], 'system:user', field)).toBe(
      'editable',
    );
  });

  it('replaces only the selected field mode', () => {
    expect(
      setFieldPermissionMode(
        ['system:user.email:editable', 'system:user.phone:readonly'],
        'system:user',
        'email',
        'hidden',
      ),
    ).toEqual(['system:user.phone:readonly', 'system:user.email:hidden']);
  });

  it('materializes catalog fields while preserving unrelated permissions and wildcard roles', () => {
    const catalog = [{ code: 'system:user', fields: [field], name: 'User' }];
    expect(materializeFieldPermissions(['custom:value'], catalog)).toEqual([
      'custom:value',
      'system:user.email:hidden',
    ]);
    expect(materializeFieldPermissions(['*'], catalog)).toEqual(['*']);
  });
});
