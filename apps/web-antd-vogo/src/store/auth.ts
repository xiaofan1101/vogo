import type { Recordable, UserInfo } from '@vben/types';

import { ref } from 'vue';
import { useRouter } from 'vue-router';

import { globalSearchHistoryKey, LOGIN_PATH } from '@vben/constants';
import { preferences } from '@vben/preferences';
import { resetAllStores, useAccessStore, useUserStore } from '@vben/stores';

import { notification } from 'ant-design-vue';
import { defineStore } from 'pinia';

import { getAccessCodesApi, getUserInfoApi, loginApi, logoutApi } from '#/api';
import {
  type AuthApi,
  identityCallbackLoginApi,
  identityPasswordLoginApi,
  verifyLoginMfaApi,
} from '#/api/core/auth';
import { stopAccountPreferences } from '#/composables/account-preferences';
import { invalidateDictOptions } from '#/composables/use-dict-options';
import { $t } from '#/locales';
import { resetRoutes } from '#/router';

export const useAuthStore = defineStore('auth', () => {
  const accessStore = useAccessStore();
  const userStore = useUserStore();
  const router = useRouter();

  const loginLoading = ref(false);
  const forcePasswordPath = '/profile?tab=password&forcePassword=1';
  const forceMfaPath = '/profile?tab=security&forceMfa=1';

  /**
   * 异步处理登录操作
   * Asynchronously handle the login process
   * @param params 登录表单数据
   * @returns 账号开启了二次验证时没有令牌，返回 mfaTicket，由登录页继续第二步
   */
  async function authLogin(
    params: Recordable<any>,
    onSuccess?: () => Promise<void> | void,
    loginRequest?: () => Promise<AuthApi.LoginResult>,
  ): Promise<{ mfaTicket?: string; userInfo: null | UserInfo }> {
    // 异步处理用户登录操作并获取 accessToken
    let userInfo: null | UserInfo = null;
    try {
      loginLoading.value = true;
      const loginResult = await (loginRequest ? loginRequest() : loginApi(params));
      if (loginResult.mfaRequired && loginResult.mfaTicket) {
        return { mfaTicket: loginResult.mfaTicket, userInfo };
      }
      const { accessToken } = loginResult;

      // 如果成功获取到 accessToken
      if (accessToken) {
        accessStore.setAccessToken(accessToken);
        // 字典选项按账号所在租户读取，换账号后不能沿用上一个账号的缓存。
        invalidateDictOptions();

        // 获取用户信息并存储到 accessStore 中
        const [fetchUserInfoResult, accessCodes] = await Promise.all([
          fetchUserInfo(),
          getAccessCodesApi(),
        ]);

        userInfo = fetchUserInfoResult;

        userStore.setUserInfo(userInfo);
        accessStore.setAccessCodes(accessCodes);

        const mustChangePassword = loginResult.mustChangePassword || userInfo?.mustChangePassword;
        const mfaSetupRequired = loginResult.mfaSetupRequired || userInfo?.mfaSetupRequired;

        if (mustChangePassword) {
          await router.push(forcePasswordPath);
        } else if (mfaSetupRequired) {
          accessStore.setLoginExpired(false);
          await router.push(forceMfaPath);
        } else if (accessStore.loginExpired) {
          accessStore.setLoginExpired(false);
        } else {
          await (onSuccess
            ? onSuccess()
            : router.push(userInfo.homePath || preferences.app.defaultHomePath));
        }

        if (userInfo?.realName) {
          notification.success({
            description: `${$t('authentication.loginSuccessDesc')}:${userInfo?.realName}`,
            duration: 3,
            message: $t('authentication.loginSuccess'),
          });
        }
      }
    } finally {
      loginLoading.value = false;
    }

    return {
      userInfo,
    };
  }

  /** 登录第二步：凭票据和动态码或恢复码换取令牌，之后与密码登录相同。 */
  async function authVerifyMfa(data: AuthApi.MfaVerifyParams) {
    return authLogin({}, undefined, () => verifyLoginMfaApi(data));
  }

  async function authIdentityLogin(
    data: { code: string; state: string } | { id: string; password: string; username: string },
  ) {
    return authLogin({}, undefined, () =>
      'code' in data ? identityCallbackLoginApi(data) : identityPasswordLoginApi(data),
    );
  }

  async function logout(redirect: boolean = true) {
    // 先停止把偏好设置保存到账号：「清空缓存并退出」刚恢复的默认值不覆盖账号里的设置。
    stopAccountPreferences();
    // 服务端没有确认注销时仍清掉本机登录，不把用户困在页面上、令牌留在浏览器里；
    // 同时明确提示会话在过期前可能仍然有效，不隐藏注销失败。
    const revoked = await logoutApi().then(
      () => true,
      () => false,
    );
    resetAllStores();
    // 移除上一个账号生成的动态路由和全局搜索历史，下一个账号登录时按自己的权限重新生成。
    resetRoutes();
    localStorage.removeItem(globalSearchHistoryKey());
    invalidateDictOptions();
    accessStore.setLoginExpired(false);
    if (!revoked) {
      notification.warning({
        description: $t('core.login.logoutUnconfirmedDesc'),
        duration: 0,
        message: $t('core.login.logoutUnconfirmed'),
      });
    }

    // 回登录页带上当前路由地址
    await router.replace({
      path: LOGIN_PATH,
      query: redirect
        ? {
            redirect: encodeURIComponent(router.currentRoute.value.fullPath),
          }
        : {},
    });
  }

  /**
   * 会话中途被要求绑定二次验证（例如管理员刚打开「要求后台账号开启二次验证」）：后端只放行绑定需要的接口，
   * 这里标记账号需要绑定并转到绑定页；已经在绑定页时不重复跳转。
   */
  async function requireMfaSetup() {
    if (userStore.userInfo && !userStore.userInfo.mfaSetupRequired) {
      userStore.setUserInfo({ ...userStore.userInfo, mfaSetupRequired: true });
    }
    const { path, query } = router.currentRoute.value;
    if (path === '/profile' && query.forceMfa === '1') {
      return;
    }
    await router.replace(forceMfaPath);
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
    fetchUserInfo,
    loginLoading,
    logout,
    requireMfaSetup,
  };
});
