import type { Employee, EmployeeDepartment } from '#/api/system/employee';

import { $t } from '#/locales';
import { joinList, labelValue } from '#/utils/list-text';

export interface DepartmentSummary {
  countLabel: string;
  label: string;
  pending: boolean;
  tooltip: string;
  unresolved: boolean;
}

export function isActiveMembership(item: EmployeeDepartment): boolean {
  return item.status === 'active' && item.deptId !== '0';
}

// 多个身份源可以映射到同一部门。摘要和主部门选项按部门去重，详情按部门归并每条任职。
export function activeDepartments(employee: Employee): Map<string, EmployeeDepartment> {
  const active = new Map<string, EmployeeDepartment>();
  for (const item of employee.departments) {
    if (isActiveMembership(item) && !active.has(item.deptId)) active.set(item.deptId, item);
  }
  return active;
}

export function departmentSummary(employee: Employee): DepartmentSummary {
  const active = activeDepartments(employee);
  const primary = active.get(employee.primaryDeptId);
  const pending = !primary && employee.primaryMode === 'pending' && active.size > 0;
  const unassigned = employee.primaryDeptId === '0' && active.size === 0;
  const others = [...active.values()].filter((item) => item !== primary);
  const ordered = primary ? [primary, ...others] : others;
  const names = joinList(ordered.map((item) => item.deptName).filter(Boolean));
  let label = primary?.deptName || '—';
  if (pending) label = $t('identity.employees.primaryPending');
  else if (unassigned) label = $t('identity.employees.unassigned');
  // 长语言下状态文字会被截断，悬停时连同部门一起显示完整文字。
  let tooltip = names;
  if (pending) tooltip = labelValue(label, names);
  else if (unassigned) tooltip = label;
  return {
    label,
    pending,
    countLabel:
      others.length > 0
        ? $t(
            primary ? 'identity.employees.moreDepartments' : 'identity.employees.departmentCount',
            { count: others.length },
          )
        : '',
    tooltip,
    unresolved: employee.departments.some((item) => item.status === 'unresolved'),
  };
}
