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
import { copy } from '../copy';
import { logoutApi } from '../member-auth';
import { setTenantInMaintenance } from '../site/maintenance-notice';
import { memberBrowser } from './browser-session';

export interface MemberState {
  balanceLogs: BalanceLogItem[];
  checkin?: CheckinStatus;
  hasLocalPassword: boolean;
  loading: boolean;
  menus: MemberMenuItem[];
  notices: MemberNoticeItem[];
  pointsLogs: PointsLogItem[];
  profile?: MemberProfile;
  /** 会员会话编号：每次会话结束（退出、改密、会话失效）加一，会员页据此清空上一个会员留下的输入。 */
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

let latestLoad = 0;

function clear(): void {
  memberBrowser.end();
  clearProfile();
}

function clearProfile() {
  latestLoad++;
  Object.assign(state, {
    session: state.session + 1,
    balanceLogs: [],
    checkin: undefined,
    hasLocalPassword: false,
    loading: false,
    menus: [],
    notices: [],
    pointsLogs: [],
    profile: undefined,
  });
}

async function load(): Promise<void> {
  const belongs = memberBrowser.capture();
  if (!memberBrowser.hint || !belongs()) return;
  const loadId = ++latestLoad;
  const current = () => loadId === latestLoad && belongs();
  state.loading = true;
  try {
    // 受限会话只能先读取安全要求，避免触发其他业务请求导致登录状态被清空。
    const profile = await getProfileApi();
    if (!current()) return;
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
    if (!current()) return;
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
    if (current()) clearProfile();
  } finally {
    if (loadId === latestLoad) state.loading = false;
  }
}

onMemberUnauthorized(clear);

async function logout(): Promise<void> {
  const current = memberBrowser.capture();
  const revoked = await logoutApi().then(
    () => true,
    () => false,
  );
  if (!current('logout')) return;
  clear();
  if (!revoked) throw new Error(copy.logoutUnconfirmed);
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
