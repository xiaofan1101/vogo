import type { RoleApi } from '#/api/system/role';

export type FieldPermissionMode = 'editable' | 'hidden' | 'readonly';

function fieldPrefix(resource: string, field: string) {
  return `${resource}.${field}:`;
}

function legacyCode(resource: string, field: string) {
  return `${resource}:${field}`;
}

export function getFieldPermissionMode(
  permissions: string[],
  resource: string,
  field: RoleApi.FieldPermissionField,
): FieldPermissionMode {
  if (permissions.includes('*')) return 'editable';
  const explicit = permissions.find((value) => value.startsWith(fieldPrefix(resource, field.code)));
  const mode = explicit?.slice(fieldPrefix(resource, field.code).length);
  if (mode === 'editable' || mode === 'hidden' || mode === 'readonly') return mode;
  if (permissions.includes(legacyCode(resource, field.code))) return 'editable';
  return field.defaultMode;
}

export function setFieldPermissionMode(
  permissions: string[],
  resource: string,
  field: string,
  mode: FieldPermissionMode,
) {
  if (permissions.includes('*')) return ['*'];
  const prefix = fieldPrefix(resource, field);
  const legacy = legacyCode(resource, field);
  return [
    ...permissions.filter((value) => !value.startsWith(prefix) && value !== legacy),
    `${prefix}${mode}`,
  ];
}

export function materializeFieldPermissions(
  permissions: string[],
  catalog: RoleApi.FieldPermissionResource[],
) {
  if (permissions.includes('*')) return ['*'];
  let result = [...permissions];
  for (const resource of catalog) {
    for (const field of resource.fields) {
      result = setFieldPermissionMode(
        result,
        resource.code,
        field.code,
        getFieldPermissionMode(permissions, resource.code, field),
      );
    }
  }
  return result;
}
