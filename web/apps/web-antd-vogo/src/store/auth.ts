import type { Recordable, UserInfo } from '@vben/types';

import type { AuthApi } from '#/api/core/auth';

import { ref } from 'vue';
import { useRouter } from 'vue-router';

import { globalSearchHistoryKey, LOGIN_PATH } from '@vben/constants';
import { preferences } from '@vben/preferences';
import { resetAllStores, useAccessStore, useUserStore } from '@vben/stores';

import { notification } from 'ant-design-vue';
import { defineStore } from 'pinia';

import { getAccessCodesApi, getUserInfoApi, loginApi, logoutApi } from '#/api';
import {
  identityCallbackLoginApi,
  identityPasswordLoginApi,
  verifyLoginMfaApi,
} from '#/api/core/auth';
import { stopAccountPreferences } from '#/composables/account-preferences';
import { invalidateDictOptions } from '#/composables/use-dict-options';
import { $t } from '#/locales';
import { resetRoutes } from '#/router';
import { ACCOUNT_SETUP_PATH } from '#/router/account-setup';
import { adminBrowser } from '#/utils/browser-session';

export const useAuthStore = defineStore('auth', () => {
  const accessStore = useAccessStore();
  const userStore = useUserStore();
  const router = useRouter();

  const loginLoading = ref(false);
  // 刚登录时输入的密码，只放在内存里：登录后必须先改密时用作「当前密码」，不用再输一遍。
  // 不需要做账号安全设置、设置完成或退出登录时清掉。
  let pendingPassword = '';

  /**
   * 异步处理登录操作
   * Asynchronously handle the login process
   * @param params 登录表单数据
   * @returns 账号开启了二次验证时暂不建立会话，返回 mfaTicket，由登录页继续第二步
   */
  async function authLogin(
    params: Recordable<unknown>,
    onSuccess?: () => Promise<void> | void,
    loginRequest?: () => Promise<AuthApi.LoginResult>,
  ): Promise<{ mfaTicket?: string; userInfo: null | UserInfo }> {
    let userInfo: null | UserInfo = null;
    if (typeof params.password === 'string' && params.password) {
      pendingPassword = params.password;
    }
    try {
      loginLoading.value = true;
      const loginResult = await (loginRequest ? loginRequest() : loginApi(params));
      if (loginResult.mfaRequired && loginResult.mfaTicket) {
        return { mfaTicket: loginResult.mfaTicket, userInfo };
      }
      if (loginResult.mfaRequired || !adminBrowser.acceptLogin()) {
        pendingPassword = '';
        notification.error({ message: $t('core.login.cookieRequired') });
        return { userInfo };
      }
      if (accessStore.loginExpired) {
        // 弹窗重新认证可能切换账号，先清除旧页面数据，重新加载当前路由的权限。
        pendingPassword = '';
        stopAccountPreferences();
        clearAccountState();
        router.go(0);
        return { userInfo };
      }
      accessStore.browserSession = adminBrowser.hint;
      // 字典选项按账号所在租户读取，换账号后不能沿用上一个账号的缓存。
      invalidateDictOptions();

      // 资料和权限码必须属于同一次登录，不能先把其中一份写进新账号的界面。
      const current = adminBrowser.capture();
      const [fetchUserInfoResult, accessCodes] = await Promise.all([
        getUserInfoApi(),
        getAccessCodesApi(),
      ]);
      if (!current()) return { userInfo };
      userInfo = fetchUserInfoResult;

      userStore.setUserInfo(userInfo);
      accessStore.setAccessCodes(accessCodes);

      const mustChangePassword = loginResult.mustChangePassword || userInfo?.mustChangePassword;
      const mfaSetupRequired = loginResult.mfaSetupRequired || userInfo?.mfaSetupRequired;

      if (mustChangePassword || mfaSetupRequired) {
        // 需要改密或绑定二次验证：留在登录页的布局里完成，再进入后台。
        accessStore.setLoginExpired(false);
        await router.push(ACCOUNT_SETUP_PATH);
      } else {
        pendingPassword = '';
        await (onSuccess
          ? onSuccess()
          : router.push(userInfo.homePath || preferences.app.defaultHomePath));
      }

      if (userInfo?.realName && current()) {
        notification.success({
          description: `${$t('authentication.loginSuccessDesc')}:${userInfo?.realName}`,
          duration: 3,
          message: $t('authentication.loginSuccess'),
        });
      }
    } catch (error) {
      pendingPassword = '';
      throw error;
    } finally {
      loginLoading.value = false;
    }

    return {
      userInfo,
    };
  }

  /** 登录第二步：凭票据和动态码或恢复码建立会话，之后与密码登录相同。 */
  async function authVerifyMfa(data: AuthApi.MfaVerifyParams) {
    return authLogin({}, undefined, () => verifyLoginMfaApi(data));
  }

  async function authIdentityLogin(
    data: { code: string; state: string } | { id: string; password: string; username: string },
  ) {
    pendingPassword = '';
    return authLogin({}, undefined, () =>
      'code' in data ? identityCallbackLoginApi(data) : identityPasswordLoginApi(data),
    );
  }

  /** 取出登录时输入的密码（只能取一次），登录后必须先改密时用作「当前密码」；没有时返回空串。 */
  function takePendingPassword(): string {
    const password = pendingPassword;
    pendingPassword = '';
    return password;
  }

  async function logout(redirect: boolean = true) {
    const current = adminBrowser.capture();
    pendingPassword = '';
    // 先停止把偏好设置保存到账号：「清空缓存并退出」刚恢复的默认值不覆盖账号里的设置。
    stopAccountPreferences();
    // 服务器不可达时无法从脚本删除 HttpOnly Cookie，禁止本机自动恢复并明确提示。
    const revoked = await logoutApi().then(
      () => true,
      () => false,
    );
    if (!current('logout')) return;
    adminBrowser.end();
    await resetSession(redirect, revoked);
  }

  async function expireSession() {
    pendingPassword = '';
    stopAccountPreferences();
    await resetSession(true, true);
  }

  function clearAccountState() {
    resetAllStores();
    // 移除上一个账号生成的动态路由和全局搜索历史，下一个账号登录时按自己的权限重新生成。
    resetRoutes();
    localStorage.removeItem(globalSearchHistoryKey());
    invalidateDictOptions();
    accessStore.setLoginExpired(false);
  }

  async function resetSession(redirect: boolean, revoked: boolean) {
    clearAccountState();
    if (!revoked) {
      notification.warning({
        description: $t('core.login.logoutUnconfirmedDesc'),
        duration: 0,
        message: $t('core.login.logoutUnconfirmed'),
      });
    }

    // 回登录页带上当前页面的地址。刚打开网页就发现会话已过期时还没进入任何页面，当前路由是初始的「/」，要用地址栏里正在打开的
    // 地址，否则从站外消息点进来的人登录后找不到原来要看的内容。
    const { fullPath, matched } = router.currentRoute.value;
    const target = matched.length > 0 ? fullPath : router.options.history.location;
    await router.replace({
      path: LOGIN_PATH,
      query: redirect ? { redirect: encodeURIComponent(target) } : {},
    });
  }

  /**
   * 会话中途被要求绑定二次验证（例如管理员刚打开「要求后台账号开启二次验证」）：后端只放行绑定需要的接口，
   * 这里标记账号需要绑定并转到账号安全设置页；已经在那个页面时不重复跳转。
   */
  async function requireMfaSetup() {
    if (userStore.userInfo && !userStore.userInfo.mfaSetupRequired) {
      userStore.setUserInfo({ ...userStore.userInfo, mfaSetupRequired: true });
    }
    if (router.currentRoute.value.path === ACCOUNT_SETUP_PATH) {
      return;
    }
    await router.replace(ACCOUNT_SETUP_PATH);
  }

  async function fetchUserInfo() {
    const userInfo = await getUserInfoApi();
    userStore.setUserInfo(userInfo);
    return userInfo;
  }

  function $reset() {
    loginLoading.value = false;
  }

  return {
    $reset,
    authLogin,
    authIdentityLogin,
    authVerifyMfa,
    expireSession,
    fetchUserInfo,
    loginLoading,
    logout,
    requireMfaSetup,
    takePendingPassword,
  };
});
