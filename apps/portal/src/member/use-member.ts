import type {
  BalanceLogItem,
  CheckinStatus,
  MemberMenuItem,
  MemberNoticeItem,
  MemberProfile,
  PointsLogItem,
} from '../api';

import { reactive, readonly } from 'vue';

import {
  getBalanceLogsApi,
  getCheckinStatusApi,
  getMemberMenusApi,
  getMemberNoticesApi,
  getPointsLogsApi,
  getProfileApi,
  onMemberUnauthorized,
} from '../api';
import { logoutApi } from '../member-auth';
import { setTenantInMaintenance } from '../site/maintenance-notice';

export const MEMBER_TOKEN_KEY = 'portalToken';

export interface MemberState {
  balanceLogs: BalanceLogItem[];
  checkin?: CheckinStatus;
  hasLocalPassword: boolean;
  loading: boolean;
  menus: MemberMenuItem[];
  notices: MemberNoticeItem[];
  pointsLogs: PointsLogItem[];
  profile?: MemberProfile;
  /** 会员会话编号：每次会话结束（退出、改密、令牌失效）加一，会员页据此清空上一个会员留下的输入。 */
  session: number;
}

const state = reactive<MemberState>({
  balanceLogs: [],
  hasLocalPassword: false,
  loading: false,
  menus: [],
  notices: [],
  pointsLogs: [],
  session: 0,
});

function clear(): void {
  localStorage.removeItem(MEMBER_TOKEN_KEY);
  Object.assign(state, {
    session: state.session + 1,
    balanceLogs: [],
    checkin: undefined,
    hasLocalPassword: false,
    menus: [],
    notices: [],
    pointsLogs: [],
    profile: undefined,
  });
}

async function load(): Promise<void> {
  if (!localStorage.getItem(MEMBER_TOKEN_KEY)) return;
  state.loading = true;
  try {
    // 受限会话只能先读取安全要求，避免触发其他业务请求导致登录状态被清空。
    const profile = await getProfileApi();
    if (profile.mustChangePassword || profile.mfaSetupRequired) {
      Object.assign(state, {
        balanceLogs: [],
        checkin: undefined,
        hasLocalPassword: false,
        menus: [],
        notices: [],
        pointsLogs: [],
        profile,
      });
      return;
    }
    const [checkin, points, balance, notices, menus] = await Promise.all([
      getCheckinStatusApi(),
      getPointsLogsApi(),
      getBalanceLogsApi(),
      getMemberNoticesApi(),
      getMemberMenusApi(),
    ]);
    setTenantInMaintenance(profile.tenantInMaintenance);
    Object.assign(state, {
      balanceLogs: balance.items,
      checkin,
      menus: menus.items,
      notices: notices.items,
      pointsLogs: points.items,
      profile,
    });
  } catch {
    clear();
  } finally {
    state.loading = false;
  }
}

onMemberUnauthorized(clear);

async function logout(): Promise<void> {
  try {
    await logoutApi();
  } finally {
    clear();
  }
}

/** 会员会话为模块级单例，页头与会员中心共享。 */
export function useMember() {
  return {
    clear,
    load,
    logout,
    setHasLocalPassword(value: boolean): void {
      state.hasLocalPassword = value;
    },
    state: readonly(state),
  };
}
