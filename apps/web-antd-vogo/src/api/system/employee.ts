import { requestClient } from '#/api/request';

export interface EmployeeDepartment {
  identityId: string;
  sourceId: string;
  sourceName: string;
  externalDeptId: string;
  deptId: string;
  deptName: string;
  status: string;
}
export interface Employee {
  id: string;
  version: number;
  primaryIdentityId: string;
  primaryDeptId: string;
  primaryMode: string;
  username: string;
  displayName: string;
  sourceName: string;
  employmentStatus: string;
  userId: string;
  local: boolean;
  departments: EmployeeDepartment[];
}
export const getEmployeesApi = (params: Record<string, unknown>) =>
  requestClient.get<{ canManage: boolean } & { items: Employee[]; total: number }>(
    '/admin/dept/members',
    { params },
  );
export const setEmployeePrimaryApi = (data: { deptId: string; id: string; version: number }) =>
  requestClient.post('/admin/dept/member-primary', data);
export const associateEmployeeApi = (data: {
  fromId: string;
  fromVersion: number;
  toId: string;
  toVersion: number;
}) => requestClient.post('/admin/dept/member-associate', data);
