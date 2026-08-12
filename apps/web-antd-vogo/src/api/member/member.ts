import { requestClient } from '#/api/request';

export namespace MemberApi {
  export interface MemberItem {
    id: string;
    userId: string;
    username: string;
    phone: string;
    email: string;
    nickname: string;
    realName: string;
    avatarAttachmentId: string;
    avatarUrl: string;
    gender: number;
    birthday: string;
    levelId: string;
    levelName: string;
    points: number;
    status: number;
    registerAt: string;
    registerIp: string;
    lastLoginAt: string;
    remark: string;
    createdAt: string;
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
    status?: number;
    remark?: string;
  }

  export interface LevelItem {
    id: string;
    name: string;
    code: string;
    pointsMin: number;
    discount: number;
    status: number;
    sort: number;
    remark: string;
    createdAt: string;
  }

  export interface LevelEditParams {
    id?: string;
    name: string;
    code: string;
    pointsMin?: number;
    discount?: number;
    status?: number;
    sort?: number;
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
}

export async function getMemberListApi(params: Record<string, any>) {
  return requestClient.get<{ items: MemberApi.MemberItem[]; total: number }>('/admin/member/list', {
    params,
  });
}

export async function editMemberApi(data: MemberApi.MemberEditParams) {
  return requestClient.post('/admin/member/edit', data);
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

export async function setMemberStatusApi(id: string, status: number) {
  return requestClient.post('/admin/member/status', { id, status });
}

export async function resetMemberPasswordApi(id: string, password: string) {
  return requestClient.post('/admin/member/reset-password', { id, password });
}

export async function exportMembersApi(params: Record<string, any>) {
  return requestClient.download<Blob>('/admin/member/export', { params });
}

export async function importMembersApi(file: File) {
  const formData = new FormData();
  formData.append('file', file);
  return requestClient.post<MemberApi.ImportResult>('/admin/member/import', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
  });
}

export async function adjustMemberPointsApi(memberId: string, points: number, reason: string) {
  return requestClient.post('/admin/member/points/adjust', { memberId, points, reason });
}

export async function getMemberLevelListApi(params: Record<string, any>) {
  return requestClient.get<{ items: MemberApi.LevelItem[]; total: number }>(
    '/admin/member/level/list',
    { params },
  );
}

export async function editMemberLevelApi(data: MemberApi.LevelEditParams) {
  return requestClient.post('/admin/member/level/edit', data);
}

export async function deleteMemberLevelApi(ids: string[]) {
  return requestClient.post('/admin/member/level/delete', { ids });
}

export async function getMemberPointsLogApi(params: Record<string, any>) {
  return requestClient.get<{ items: MemberApi.PointsLogItem[]; total: number }>(
    '/admin/member/points-log/list',
    { params },
  );
}

export async function getMemberLoginLogApi(params: Record<string, any>) {
  return requestClient.get<{ items: MemberApi.LoginLogItem[]; total: number }>(
    '/admin/member/login-log/list',
    { params },
  );
}
