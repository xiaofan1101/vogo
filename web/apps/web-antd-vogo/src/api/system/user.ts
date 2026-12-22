import type { AuditInfo } from '#/api/core/audit';
import type { ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';

import { requestClient } from '#/api/request';
import { stepUpPost } from '#/api/step-up';

export namespace UserApi {
  export interface Item extends AuditInfo {
    identitySourceId?: string;
    id: string;
    username: string;
    realName: string;
    /** 头像的签名访问地址，有效期有限，没有头像时为空 */
    avatar: string;
    /** 头像附件，编辑时原样提交表示不换头像；'0' 表示没有头像 */
    avatarAttachmentId: string;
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
    /** 管理员要求该账号下次登录时改密，受字段权限控制 */
    passwordChangeRequested?: boolean;
    isLocked: boolean;
    /** 是否已开启二次验证 */
    mfaEnabled: boolean;
    /** 恢复租户备份时账号名撞上、被自动改名前的账号名；空表示没有待处理的自动改名 */
    restoreRenamedFrom?: string;
    /** 恢复租户备份时自动改名的时间（UTC，RFC 3339） */
    restoreRenamedAt?: string;
    status: number;
    remark: string;
  }
  export interface ListParams extends ListOrder {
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
    /** 头像附件：'0' 表示没有头像；换头像时先用 uploadUserAvatarApi 上传 */
    avatarAttachmentId?: string;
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
    remark?: string;
  }
  export interface Profile {
    identitySourceId?: string;
    userId: string;
    username: string;
    realName: string;
    email: string;
    phone: string;
    gender: number;
    /** 以下只读：所属部门、岗位、角色，最近登录和创建时间 */
    deptName: string;
    postNames: string[];
    roleNames: string[];
    lastLoginAt?: string;
    createdAt?: string;
  }
  export interface ProfileUpdateParams {
    realName: string;
    email: string;
    phone: string;
    gender: number;
  }
  export interface AvatarUploadResult {
    attachmentId: string;
    /** 签名访问地址，在 expiresAt（Unix 秒）之前有效 */
    url: string;
    expiresAt: number;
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

/** 新增用户 */
export async function createUserApi(data: CreatePayload<UserApi.EditParams>) {
  return stepUpPost('/admin/user/create', data);
}

/** 修改用户 */
export async function updateUserApi(data: UpdatePayload<UserApi.EditParams>) {
  return stepUpPost('/admin/user/update', data);
}

/** 删除用户 */
export async function deleteUserApi(ids: string[]) {
  return requestClient.post('/admin/user/delete', { ids });
}

/** 设置用户状态 */
export async function setUserStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/user/status', { ids, status });
}

export async function setUserPasswordChangeRequestApi(ids: string[], action: 'cancel' | 'require') {
  return requestClient.post('/admin/user/password-change-request', { ids, action });
}

/** 为选中的用户设置同一个新密码 */
export async function resetUserPasswordApi(ids: string[], password: string) {
  return stepUpPost('/admin/user/reset-password', { ids, password });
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

/** 把恢复备份时的自动改名标记为已处理：清掉标记，账号名不变。 */
export async function markUserRestoreRenameHandledApi(id: string) {
  return requestClient.post('/admin/user/restore-rename-handled', { id });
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

export async function updateCurrentUserProfileApi(data: UserApi.ProfileUpdateParams) {
  return stepUpPost('/admin/user/profile', data);
}

/** 上传头像图片：只保存图片，个人中心再用 setCurrentUserAvatarApi 设置，用户管理在保存账号时引用 */
export async function uploadUserAvatarApi(file: File) {
  const formData = new FormData();
  formData.append('file', file);
  return requestClient.post<UserApi.AvatarUploadResult>('/admin/user/avatar/upload', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
  });
}

/** 设置当前账号的头像；'0' 表示移除头像 */
export async function setCurrentUserAvatarApi(avatarAttachmentId: string) {
  return requestClient.post('/admin/user/profile/avatar', { avatarAttachmentId });
}

export async function getNotificationPreferencesApi() {
  return requestClient.get<UserApi.NotificationPreferences>('/admin/user/notification-preferences');
}

/** 管理员关闭「账户安全」提醒时要输入自己的动态码。 */
export async function updateNotificationPreferencesApi(data: UserApi.NotificationPreferences) {
  return stepUpPost('/admin/user/notification-preferences', data);
}
