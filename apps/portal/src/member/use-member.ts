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
} from '../api';
import { logoutApi } from '../member-auth';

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
}

const state = reactive<MemberState>({
  balanceLogs: [],
  hasLocalPassword: false,
  loading: false,
  menus: [],
  notices: [],
  pointsLogs: [],
});

function clear(): void {
  localStorage.removeItem(MEMBER_TOKEN_KEY);
  Object.assign(state, {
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
    const [profile, checkin, points, balance, notices, menus] = await Promise.all([
      getProfileApi(),
      getCheckinStatusApi(),
      getPointsLogsApi(),
      getBalanceLogsApi(),
      getMemberNoticesApi(),
      getMemberMenusApi(),
    ]);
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
