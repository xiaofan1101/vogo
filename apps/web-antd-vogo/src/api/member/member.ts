import { requestClient } from "#/api/request";

export namespace MemberApi {
  export interface MemberItem {
    id: number;
    username: string;
    phone: string;
    email: string;
    nickname: string;
    avatar: string;
    gender: number;
    levelId: number;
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
    id?: number;
    username: string;
    phone?: string;
    email?: string;
    password?: string;
    nickname?: string;
    avatar?: string;
    gender?: number;
    levelId?: number;
    status?: number;
    remark?: string;
  }

  export interface LevelItem {
    id: number;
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
    id?: number;
    name: string;
    code: string;
    pointsMin?: number;
    discount?: number;
    status?: number;
    sort?: number;
    remark?: string;
  }

  export interface PointsLogItem {
    id: number;
    memberId: number;
    username: string;
    changeType: string;
    points: number;
    balance: number;
    reason: string;
    createdAt: string;
  }

  export interface LoginLogItem {
    id: number;
    memberId: number;
    username: string;
    ip: string;
    userAgent: string;
    success: boolean;
    message: string;
    createdAt: string;
  }
}

export async function getMemberListApi(params: Record<string, any>) {
  return requestClient.get<{ items: MemberApi.MemberItem[]; total: number }>("/admin/member/list", {
    params,
  });
}

export async function editMemberApi(data: MemberApi.MemberEditParams) {
  return requestClient.post("/admin/member/edit", data);
}

export async function deleteMemberApi(ids: number[]) {
  return requestClient.post("/admin/member/delete", { ids });
}

export async function setMemberStatusApi(id: number, status: number) {
  return requestClient.post("/admin/member/status", { id, status });
}

export async function resetMemberPasswordApi(id: number, password: string) {
  return requestClient.post("/admin/member/reset-password", { id, password });
}

export async function adjustMemberPointsApi(memberId: number, points: number, reason: string) {
  return requestClient.post("/admin/member/points/adjust", { memberId, points, reason });
}

export async function getMemberLevelListApi(params: Record<string, any>) {
  return requestClient.get<{ items: MemberApi.LevelItem[]; total: number }>(
    "/admin/member/level/list",
    { params },
  );
}

export async function editMemberLevelApi(data: MemberApi.LevelEditParams) {
  return requestClient.post("/admin/member/level/edit", data);
}

export async function deleteMemberLevelApi(ids: number[]) {
  return requestClient.post("/admin/member/level/delete", { ids });
}

export async function getMemberPointsLogApi(params: Record<string, any>) {
  return requestClient.get<{ items: MemberApi.PointsLogItem[]; total: number }>(
    "/admin/member/points-log/list",
    { params },
  );
}

export async function getMemberLoginLogApi(params: Record<string, any>) {
  return requestClient.get<{ items: MemberApi.LoginLogItem[]; total: number }>(
    "/admin/member/login-log/list",
    { params },
  );
}
