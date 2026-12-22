import type { AuditInfo } from '#/api/core/audit';
import type { ListDateParams, ListOrder } from '#/api/core/list';
import type { SiblingOrder } from '#/api/core/sibling-order';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';

export namespace MemberApi {
  export interface CheckinListParams extends ListDateParams, ListOrder {
    memberId?: string;
    /** Business-date filters; createdFrom/createdTo filter the actual check-in time. */
    beginDate?: string;
    endDate?: string;
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
  }

  export interface NoticeListParams extends ListDateParams, ListOrder {
    keyword?: string;
    status?: number;
    targetType?: string;
  }

  export interface BalanceLogListParams extends ListDateParams, ListOrder {
    memberId?: string;
    changeType?: string;
    username?: string;
    bizNo?: string;
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
  }

  export interface GroupListParams extends ListDateParams, ListOrder {
    keyword?: string;
    status?: number;
  }

  export interface LoginLogListParams extends ListDateParams, ListOrder {
    keyword?: string;
    success?: string;
    ip?: string;
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
  }

  export interface PointsLogListParams extends ListDateParams, ListOrder {
    memberId?: string;
    username?: string;
    changeType?: string;
    reason?: string;
    /** 为 true 时后端数真实总数（最多 10 秒），见 useListTotal。 */
    exactTotal?: boolean;
  }

  export interface LevelListParams extends ListDateParams, ListOrder {
    keyword?: string;
    status?: number;
  }

  export interface MemberItem extends AuditInfo {
    hasLocalPassword: boolean;
    mfaEnabled: boolean;
    passwordChangeRequested: boolean;
    isLocked: boolean;
    lockedUntil: string;
    validFrom: string;
    validUntil: string;
    id: string;
    userId: string;
    username: string;
    phone: string;
    email: string;
    /** 邮箱是否经会员验证；后台修改邮箱后需要会员重新验证。 */
    emailVerified: boolean;
    nickname: string;
    realName: string;
    avatarAttachmentId: string;
    avatarUrl: string;
    gender: number;
    birthday: string;
    levelId: string;
    levelName: string;
    groupId: string;
    groupName: string;
    points: number;
    balance: number;
    status: number;
    registerAt: string;
    registerIp: string;
    /** 注册时同意的用户协议、隐私政策版本和同意时间；后台创建、导入的会员为空。 */
    termsVersion: string;
    privacyVersion: string;
    legalAcceptedAt: string;
    lastLoginAt: string;
    remark: string;
  }

  export interface MemberEditParams {
    id?: string;
    username: string;
    phone?: string;
    email?: string;
    password?: string;
    nickname?: string;
    realName?: string;
    avatarAttachmentId?: string;
    gender?: number;
    birthday?: string;
    levelId?: string;
    groupId?: string;
    status?: number;
    remark?: string;
  }

  export interface LevelItem extends AuditInfo {
    id: string;
    name: string;
    code: string;
    pointsMin: number;
    discount: number;
    status: number;
    remark: string;
  }

  export interface LevelEditParams {
    id?: string;
    name: string;
    code: string;
    pointsMin?: number;
    discount?: number;
    status?: number;
    remark?: string;
  }

  export interface PointsLogItem {
    id: string;
    memberId: string;
    username: string;
    changeType: string;
    points: number;
    balance: number;
    reason: string;
    createdAt: string;
  }

  export interface LoginLogItem {
    id: string;
    memberId: string;
    username: string;
    ip: string;
    userAgent: string;
    success: boolean;
    message: string;
    createdAt: string;
  }

  export interface ImportResult {
    imported: number;
    failed: number;
    errors: string[];
  }

  export interface AvatarUploadResult {
    attachmentId: string;
    url: string;
  }

  export interface GroupItem extends AuditInfo {
    id: string;
    name: string;
    code: string;
    status: number;
    sort: number;
    remark: string;
    menuIds: string[];
  }

  export interface MenuItem extends AuditInfo {
    id: string;
    pid: string;
    name: string;
    path: string;
    icon: string;
    menuType: 'link' | 'menu';
    external: boolean;
    status: number;
    sort: number;
    remark: string;
  }

  export interface BalanceLogItem {
    id: string;
    memberId: string;
    username: string;
    changeType: string;
    amount: number;
    beforeBalance: number;
    afterBalance: number;
    bizNo: string;
    reason: string;
    createdBy: string;
    createdAt: string;
  }

  export interface CheckinItem {
    id: string;
    memberId: string;
    username: string;
    checkinDate: string;
    rewardPoints: number;
    createdAt: string;
  }

  export interface NoticeItem extends AuditInfo {
    id: string;
    title: string;
    content: string;
    targetType: 'all' | 'groups' | 'members';
    targetIds: string[];
    status: number;
    publishedAt: string;
    remark: string;
    recipientCount: number;
    readCount: number;
  }

  export interface NoticeRecipientItem {
    memberId: string;
    username: string;
    isRead: boolean;
    readAt: string;
    createdAt: string;
  }
}

export async function getMemberListApi(
  params: ListOrder & Record<string, any>,
  options?: ListRequestOptions,
) {
  return requestClient.get<{
    items: MemberApi.MemberItem[];
    searchableFields: string[];
    total: number;
    totalCapped?: boolean;
  }>('/admin/member/list', { params, ...options });
}

export async function createMemberApi(data: CreatePayload<MemberApi.MemberEditParams>) {
  return requestClient.post('/admin/member/create', data);
}

export async function updateMemberApi(data: UpdatePayload<MemberApi.MemberEditParams>) {
  return requestClient.post('/admin/member/update', data);
}

export async function uploadMemberAvatarApi(file: File) {
  const formData = new FormData();
  formData.append('file', file);
  return requestClient.post<MemberApi.AvatarUploadResult>('/admin/member/avatar/upload', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
  });
}

export async function deleteMemberApi(ids: string[]) {
  return requestClient.post('/admin/member/delete', { ids });
}

export async function setMemberStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/member/status', { ids, status });
}

export async function resetMemberPasswordApi(id: string, password: string) {
  return requestClient.post('/admin/member/reset-password', { id, password });
}

/** 重置会员二次验证：会员丢了验证器又没有恢复码时使用，会员的全部会话随之失效。 */
export async function resetMemberMfaApi(id: string, operatorCode: string) {
  return requestClient.post('/admin/member/reset-mfa', { id, operatorCode });
}

export async function importMembersApi(file: File) {
  const formData = new FormData();
  formData.append('file', file);
  return requestClient.post<MemberApi.ImportResult>('/admin/member/import', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
  });
}

export async function adjustMemberPointsApi(
  memberId: string,
  points: number,
  reason: string,
  requestId: string,
) {
  return requestClient.post<{ logId: string; balance: number }>('/admin/member/points/adjust', {
    memberId,
    points,
    reason,
    requestId,
  });
}

export async function getMemberLevelListApi(params: MemberApi.LevelListParams) {
  return requestClient.get<{ items: MemberApi.LevelItem[]; total: number }>(
    '/admin/member/level/list',
    { params },
  );
}

export async function createMemberLevelApi(data: CreatePayload<MemberApi.LevelEditParams>) {
  return requestClient.post('/admin/member/level/create', data);
}

export async function updateMemberLevelApi(data: UpdatePayload<MemberApi.LevelEditParams>) {
  return requestClient.post('/admin/member/level/update', data);
}

export async function deleteMemberLevelApi(ids: string[]) {
  return requestClient.post('/admin/member/level/delete', { ids });
}

export async function setMemberLevelStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/member/level/status', { ids, status });
}

export async function getMemberPointsLogApi(
  params: MemberApi.PointsLogListParams,
  options?: ListRequestOptions,
) {
  return requestClient.get<{
    items: MemberApi.PointsLogItem[];
    total: number;
    totalCapped?: boolean;
  }>('/admin/member/points-log/list', { params, ...options });
}

export async function getMemberLoginLogApi(
  params: MemberApi.LoginLogListParams,
  options?: ListRequestOptions,
) {
  return requestClient.get<{
    items: MemberApi.LoginLogItem[];
    total: number;
    totalCapped?: boolean;
  }>('/admin/member/login-log/list', { params, ...options });
}

export function getMemberGroupListApi(params: MemberApi.GroupListParams) {
  return requestClient.get<{ items: MemberApi.GroupItem[]; total: number }>(
    '/admin/member/group/list',
    { params },
  );
}

export function createMemberGroupApi(data: CreatePayload<Partial<MemberApi.GroupItem>>) {
  return requestClient.post<{ id: string }>('/admin/member/group/create', data);
}

export function updateMemberGroupApi(data: UpdatePayload<Partial<MemberApi.GroupItem>>) {
  return requestClient.post<{ id: string }>('/admin/member/group/update', data);
}

export function deleteMemberGroupApi(ids: string[]) {
  return requestClient.post('/admin/member/group/delete', { ids });
}

export function setMemberGroupStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/member/group/status', { ids, status });
}

export function setMembersGroupApi(memberIds: string[], groupId?: string) {
  return requestClient.post('/admin/member/group/set-members', {
    groupId: groupId || 0,
    memberIds,
  });
}

export function getMemberMenuListApi() {
  return requestClient.get<{ items: MemberApi.MenuItem[] }>('/admin/member/menu/list');
}

export function createMemberMenuApi(data: CreatePayload<Partial<MemberApi.MenuItem>>) {
  return requestClient.post<{ id: string }>('/admin/member/menu/create', data);
}

export function updateMemberMenuApi(data: UpdatePayload<Partial<MemberApi.MenuItem>>) {
  return requestClient.post<{ id: string }>('/admin/member/menu/update', data);
}

export function deleteMemberMenuApi(ids: string[]) {
  return requestClient.post('/admin/member/menu/delete', { ids });
}

export function setMemberMenuStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/member/menu/status', { ids, status });
}

export function adjustMemberBalanceApi(
  memberId: string,
  amount: number,
  bizNo: string,
  reason: string,
) {
  return requestClient.post('/admin/member/balance/adjust', { amount, bizNo, memberId, reason });
}

export function getMemberBalanceLogApi(
  params: MemberApi.BalanceLogListParams,
  options?: ListRequestOptions,
) {
  return requestClient.get<{
    items: MemberApi.BalanceLogItem[];
    total: number;
    totalCapped?: boolean;
  }>('/admin/member/balance-log/list', { params, ...options });
}

export function getMemberCheckinListApi(
  params: MemberApi.CheckinListParams,
  options?: ListRequestOptions,
) {
  return requestClient.get<{
    items: MemberApi.CheckinItem[];
    total: number;
    totalCapped?: boolean;
  }>('/admin/member/checkin/list', { params, ...options });
}

export function getMemberNoticeListApi(params: MemberApi.NoticeListParams) {
  return requestClient.get<{ items: MemberApi.NoticeItem[]; total: number }>(
    '/admin/member/notice/list',
    { params },
  );
}

export function createMemberNoticeApi(data: CreatePayload<Partial<MemberApi.NoticeItem>>) {
  return requestClient.post<{ id: string }>('/admin/member/notice/create', data);
}

export function updateMemberNoticeApi(data: UpdatePayload<Partial<MemberApi.NoticeItem>>) {
  return requestClient.post<{ id: string }>('/admin/member/notice/update', data);
}

export function deleteMemberNoticeApi(ids: string[]) {
  return requestClient.post('/admin/member/notice/delete', { ids });
}

export function setMemberNoticeStatusApi(ids: string[], status: number) {
  return requestClient.post('/admin/member/notice/status', { ids, status });
}

export function getMemberNoticeRecipientsApi(
  params: Record<string, any>,
  options?: ListRequestOptions,
) {
  return requestClient.get<{
    items: MemberApi.NoticeRecipientItem[];
    total: number;
    totalCapped?: boolean;
  }>('/admin/member/notice/recipients', { params, ...options });
}

export function sortMemberMenuApi(order: SiblingOrder) {
  return requestClient.post('/admin/member/menu/sort', order);
}
