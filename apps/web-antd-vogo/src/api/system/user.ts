import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace UserApi {
  export interface Item extends AuditInfo {
    identitySourceId?: string;
    id: string;
    username: string;
    realName: string;
    avatar: string;
    email: string;
    phone: string;
    gender: number;
    deptId: string;
    deptName: string;
    postIds: string;
    roleIds: string[];
    /** 生效的角色（含身份源授予）名称 */
    roleNames?: string[];
    /** 岗位名称，受岗位字段权限控制 */
    postNames?: string[];
    /** 最近一次登录成功的时间，从未登录时为空 */
    lastLoginAt?: string;
    isPlatformSuperAdmin: boolean;
    isLastPlatformSuperAdmin: boolean;
    deptScopeIds?: string[];
    validFrom?: string;
    validUntil?: string;
    lockedUntil?: string;
    isLocked: boolean;
    /** 是否已开启二次验证 */
    mfaEnabled: boolean;
    status: number;
    sort: number;
    remark: string;
  }
  export interface ListParams {
    filters?: string;
    phone?: string;
    email?: string;
    roleId?: string;
    lockedState?: string;
    createdFrom?: string;
    createdTo?: string;
    page?: number;
    pageSize?: number;
    username?: string;
    realName?: string;
    deptId?: string;
    status?: number;
  }
  export interface EditParams {
    id?: string;
    username: string;
    password?: string;
    realName?: string;
    avatar?: string;
    email?: string;
    phone?: string;
    gender?: number;
    deptId?: string;
    postIds?: string;
    roleIds?: string[];
    deptScopeIds?: string[];
    validFrom?: string;
    validUntil?: string;
    status?: number;
    sort?: number;
    remark?: string;
  }
  export interface Profile {
    identitySourceId?: string;
    userId: string;
    username: string;
    realName: string;
    avatar: string;
    email: string;
    phone: string;
    gender: number;
  }
  export interface NotificationPreferences {
    accountSecurity: boolean;
    systemMessage: boolean;
    todoTask: boolean;
  }
  export interface ImportResult {
    imported: number;
    failed: number;
    errors: string[];
  }
}

/** 获取用户列表 */
export async function getUserListApi(params: UserApi.ListParams) {
  return requestClient.get<{ items: UserApi.Item[]; searchableFields: string[]; total: number }>(
    '/admin/user/list',
    {
      params,
    },
  );
}

/** 编辑用户 */
export async function editUserApi(data: UserApi.EditParams) {
  return requestClient.post('/admin/user/edit', data);
}

/** 删除用户 */
export async function deleteUserApi(ids: string[]) {
  return requestClient.post('/admin/user/delete', { ids });
}

/** 设置用户状态 */
export async function setUserStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/user/status', { ids, status });
}

/** 为选中的用户设置同一个新密码 */
export async function resetUserPasswordApi(ids: string[], password: string) {
  return requestClient.post('/admin/user/reset-password', { ids, password });
}

/** 批量调整用户部门；0 表示未分配 */
export async function setUserDeptApi(ids: string[], deptId: string) {
  return requestClient.post('/admin/user/dept', { deptId, ids });
}

/** 手动锁定用户 */
export async function lockUserApi(id: string, lockedUntil: string) {
  return requestClient.post('/admin/user/lock', { id, lockedUntil });
}

/** 解除用户登录锁定 */
export async function unlockUserApi(id: string) {
  return requestClient.post('/admin/user/unlock', { id });
}

export async function importUsersApi(file: File) {
  const formData = new FormData();
  formData.append('file', file);
  return requestClient.post<UserApi.ImportResult>('/admin/user/import', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
  });
}

/** 修改当前用户密码 */
export async function changeCurrentUserPasswordApi(data: {
  newPassword: string;
  oldPassword: string;
}) {
  return requestClient.post('/admin/user/change-password', data);
}

export async function getCurrentUserProfileApi() {
  return requestClient.get<UserApi.Profile>('/admin/user/profile');
}

export async function updateCurrentUserProfileApi(
  data: Omit<UserApi.Profile, 'userId' | 'username'>,
) {
  return requestClient.post('/admin/user/profile', data);
}

export async function getNotificationPreferencesApi() {
  return requestClient.get<UserApi.NotificationPreferences>('/admin/user/notification-preferences');
}

export async function updateNotificationPreferencesApi(data: UserApi.NotificationPreferences) {
  return requestClient.post('/admin/user/notification-preferences', data);
}
