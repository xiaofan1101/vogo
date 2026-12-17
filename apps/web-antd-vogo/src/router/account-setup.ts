/** 首次登录等必须先完成的账号安全设置页：在登录页的布局里修改密码、绑定二次验证。 */
export const ACCOUNT_SETUP_PATH = '/auth/account-setup';

/**
 * 必须先处理的账号要求：初始密码、过期密码或管理员要求改密时要先修改密码，租户要求二次验证时要先绑定。在这些要求完成前，
 * 进入后台的任何页面都转到账号安全设置页；后端同样只放行完成这些设置需要的接口。
 */
export function accountSetupRoute(
  userInfo: null | undefined | { mfaSetupRequired?: boolean; mustChangePassword?: boolean },
  toPath: string,
) {
  if (toPath === ACCOUNT_SETUP_PATH) return null;
  if (userInfo?.mustChangePassword || userInfo?.mfaSetupRequired) {
    return { path: ACCOUNT_SETUP_PATH, replace: true };
  }
  return null;
}
