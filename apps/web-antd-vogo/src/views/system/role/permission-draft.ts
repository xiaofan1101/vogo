import type { RoleApi } from '#/api/system/role';

export interface PermissionDraft {
  name: string;
  code: string;
  status: number;
  sort?: number;
  remark: string;
  validFrom?: string;
  validUntil?: string;
  menuIds: string[];
  dataScope: number;
  deptIds: string[];
  fieldPermissions: string[];
  apiPermissions: string[];
}
export type PermissionSection = 'api' | 'basic' | 'data' | 'features' | 'fields';
export interface PermissionChange {
  section: PermissionSection;
  key: string;
  label: string;
  before: string;
  after: string;
}

export function draftFromWorkspace(workspace: RoleApi.Workspace): PermissionDraft {
  const role = workspace.role;
  return {
    name: role.name || '',
    code: role.code || '',
    status: role.status ?? 1,
    sort: role.id && role.id !== '0' ? role.sort : undefined,
    remark: role.remark || '',
    validFrom: role.validFrom || undefined,
    validUntil: role.validUntil || undefined,
    menuIds: [...workspace.menuIds],
    dataScope: role.dataScope,
    deptIds: [...(role.deptIds || [])],
    fieldPermissions: [...(role.fieldPermissions || [])],
    apiPermissions: [...(role.apiPermissions || [])],
  };
}

// 复制角色只带走权限配置；名称和编码另起，状态与有效期按新角色重新开始。
export function copyDraftFromWorkspace(
  source: RoleApi.Workspace,
  nameSuffix: string,
): PermissionDraft {
  const draft = draftFromWorkspace(source);
  return {
    ...draft,
    code: `${draft.code}_copy`,
    name: `${draft.name}${nameSuffix}`,
    status: 1,
    sort: undefined,
    validFrom: undefined,
    validUntil: undefined,
  };
}

export function descendants(id: string, items: { id: string; pid: string }[]): string[] {
  const found = new Set<string>([id]);
  const queue = [id];
  for (let index = 0; index < queue.length; index++) {
    for (const item of items)
      if (item.pid === queue[index] && !found.has(item.id)) {
        found.add(item.id);
        queue.push(item.id);
      }
  }
  return [...found];
}

/**
 * Selecting an action includes its ancestors; removing an entry removes descendants.
 * retained 是角色保存时已有的菜单：后端对原有菜单不检查「可授出」，撤销改动或重新勾回时同样放行，
 * 否则取消上级页面连带删掉的不可授出操作就再也加不回来，只能放弃整次编辑。
 */
export function changeMenuGrant(
  ids: string[],
  id: string,
  allowed: boolean,
  menus: RoleApi.PermissionMenu[],
  retained: string[] = [],
): string[] {
  const selected = new Set(ids);
  if (allowed) {
    const kept = new Set(retained);
    const visited = new Set<string>();
    let current = menus.find((item) => item.id === id);
    while (current && !visited.has(current.id)) {
      if (!current.assignable && !kept.has(current.id)) return ids;
      visited.add(current.id);
      current = menus.find((item) => item.id === current?.pid);
    }
    for (const value of visited) selected.add(value);
  } else {
    for (const value of descendants(id, menus)) selected.delete(value);
  }
  return [...selected].toSorted();
}

export function grantPages(
  ids: string[],
  pages: string[],
  mode: 'all' | 'none' | 'read',
  menus: RoleApi.PermissionMenu[],
) {
  let result = [...ids];
  for (const pageId of pages) {
    result = changeMenuGrant(result, pageId, mode !== 'none', menus);
    if (mode === 'none') continue;
    const children = new Set(descendants(pageId, menus));
    for (const item of menus) {
      if (
        children.has(item.id) &&
        item.type === 3 &&
        item.assignable &&
        (mode === 'all' || item.readOnly)
      ) {
        result = changeMenuGrant(result, item.id, true, menus);
      }
    }
  }
  return result;
}

/** 角色授权里见过的部门：名称和操作人能看到的各级上级（从顶层到直接上级）。部门按上级分批取，没取到的部门不在里面。 */
export interface DeptInfo {
  ancestors: string[];
  name: string;
}
export type DeptIndex = ReadonlyMap<string, DeptInfo>;

/** 补充部门包含全部下级：已经选了上级的部门不再单独保存。 */
export function normalizeDepartments(ids: string[], departments: DeptIndex) {
  const selected = new Set(ids);
  return [...selected]
    .filter((id) => !departments.get(id)?.ancestors.some((ancestor) => selected.has(ancestor)))
    .toSorted();
}

/** 部门的某个上级已被选为补充部门时，它随上级生效。 */
export function inheritedDepartment(id: string, deptIds: string[], departments: DeptIndex) {
  return !!departments.get(id)?.ancestors.some((ancestor) => deptIds.includes(ancestor));
}

function fieldMap(values: string[]) {
  return Object.fromEntries(
    values.map((value) => {
      const colon = value.lastIndexOf(':');
      return [value.slice(0, colon), value.slice(colon + 1)];
    }),
  );
}

export function permissionChanges(
  before: PermissionDraft,
  after: PermissionDraft,
  workspace: RoleApi.Workspace,
  departments: DeptIndex,
): PermissionChange[] {
  const changes: PermissionChange[] = [];
  const add = (section: PermissionSection, key: string, label: string, a: string, b: string) => {
    if (a !== b) changes.push({ section, key, label, before: a, after: b });
  };
  for (const key of [
    'name',
    'code',
    'status',
    'sort',
    'remark',
    'validFrom',
    'validUntil',
  ] as const) {
    add('basic', key, key, String(before[key] ?? ''), String(after[key] ?? ''));
  }
  for (const menu of workspace.menus) {
    add(
      'features',
      menu.id,
      menu.title,
      String(before.menuIds.includes(menu.id)),
      String(after.menuIds.includes(menu.id)),
    );
  }
  add('data', 'dataScope', 'dataScope', String(before.dataScope), String(after.dataScope));
  // 部门按上级分批取，只比较两边选过的部门；名称还没取到时先显示部门 ID。
  for (const id of [...new Set([...before.deptIds, ...after.deptIds])].toSorted()) {
    add(
      'data',
      id,
      departments.get(id)?.name ?? id,
      String(before.deptIds.includes(id)),
      String(after.deptIds.includes(id)),
    );
  }
  const a = fieldMap(before.fieldPermissions);
  const b = fieldMap(after.fieldPermissions);
  for (const resource of workspace.fields)
    for (const field of resource.fields) {
      const key = `${resource.code}.${field.code}`;
      add(
        'fields',
        key,
        `${resource.name} · ${field.name}`,
        a[key] || 'default',
        b[key] || 'default',
      );
    }
  for (const api of workspace.apis) {
    add(
      'api',
      api.code,
      api.name,
      String(before.apiPermissions.includes(api.code)),
      String(after.apiPermissions.includes(api.code)),
    );
  }
  return changes;
}

export function revertPermissionChange(
  draft: PermissionDraft,
  baseline: PermissionDraft,
  change: PermissionChange,
  workspace: RoleApi.Workspace,
  departments: DeptIndex,
) {
  const result: PermissionDraft = JSON.parse(JSON.stringify(draft));
  const restore = (key: 'apiPermissions' | 'deptIds' | 'menuIds') => {
    const ids = result[key].filter((id) => id !== change.key);
    result[key] = baseline[key].includes(change.key) ? [...ids, change.key] : ids;
  };
  if (change.section === 'features')
    result.menuIds = changeMenuGrant(
      result.menuIds,
      change.key,
      baseline.menuIds.includes(change.key),
      workspace.menus,
      baseline.menuIds,
    );
  else if (change.section === 'api') restore('apiPermissions');
  else if (change.section === 'fields') {
    const prefix = `${change.key}:`;
    result.fieldPermissions = [
      ...result.fieldPermissions.filter((value) => !value.startsWith(prefix)),
      ...baseline.fieldPermissions.filter((value) => value.startsWith(prefix)),
    ];
  } else if (change.section === 'data') {
    if (change.key === 'dataScope') result.dataScope = baseline.dataScope;
    else {
      restore('deptIds');
      result.deptIds = normalizeDepartments(result.deptIds, departments);
    }
  } else Object.assign(result, { [change.key]: baseline[change.key as keyof PermissionDraft] });
  return result;
}
