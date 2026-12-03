import type { Router } from 'vue-router';

import { LOGIN_PATH } from '@vben/constants';
import { preferences } from '@vben/preferences';
import { useAccessStore, useUserStore } from '@vben/stores';
import { startProgress, stopProgress } from '@vben/utils';

import { getAccessCodesApi } from '#/api/core/auth';
import { loadAccountPreferences } from '#/composables/account-preferences';
import { accessRoutes, coreRouteNames } from '#/router/routes';
import { useAuthStore } from '#/store';

import { generateAccess } from './access';
import {
  canOpenPage,
  decodeInAppPath,
  resolveAccessibleHomePath,
  resolveLoginRedirect,
} from './login-landing';

const FORCE_PASSWORD_PATH = '/profile';
const FORCE_PASSWORD_QUERY = { forcePassword: '1', tab: 'password' };
const FORCE_MFA_QUERY = { forceMfa: '1', tab: 'security' };

/**
 * 必须先处理的账号要求：初始密码要先修改，租户要求二次验证时要先绑定。只放行个人中心，后端同样拦截其他接口。
 */
export function forcedProfileRoute(
  userInfo: null | undefined | { mfaSetupRequired?: boolean; mustChangePassword?: boolean },
  toPath: string,
) {
  if (toPath === FORCE_PASSWORD_PATH) return null;
  if (userInfo?.mustChangePassword) {
    return { path: FORCE_PASSWORD_PATH, query: FORCE_PASSWORD_QUERY, replace: true };
  }
  if (userInfo?.mfaSetupRequired) {
    return { path: FORCE_PASSWORD_PATH, query: FORCE_MFA_QUERY, replace: true };
  }
  return null;
}

/**
 * 通用守卫配置
 * @param router
 */
function setupCommonGuard(router: Router) {
  // 记录已经加载的页面
  const loadedPaths = new Set<string>();

  router.beforeEach((to) => {
    to.meta.loaded = loadedPaths.has(to.path);

    // 页面加载进度条
    if (!to.meta.loaded && preferences.transition.progress) {
      startProgress();
    }
    return true;
  });

  router.afterEach((to) => {
    // 记录页面是否加载,如果已经加载，后续的页面切换动画等效果不在重复执行

    loadedPaths.add(to.path);

    // 关闭页面加载进度条
    if (preferences.transition.progress) {
      stopProgress();
    }
  });
}

/**
 * 权限访问守卫配置
 * @param router
 */
function setupAccessGuard(router: Router) {
  router.beforeEach(async (to, from) => {
    const accessStore = useAccessStore();
    const userStore = useUserStore();
    const authStore = useAuthStore();

    // 基本路由，这些路由不需要进入权限拦截
    if (coreRouteNames.includes(to.name as string)) {
      if (to.path === LOGIN_PATH && accessStore.accessToken) {
        if (accessStore.isAccessChecked) {
          const homePath = resolveAccessibleHomePath(
            router,
            accessStore.accessMenus,
            accessStore.accessRoutes,
            userStore.userInfo?.homePath,
            preferences.app.defaultHomePath,
          );
          return resolveLoginRedirect(
            router,
            to.query.redirect,
            homePath,
            accessStore.accessRoutes,
          );
        }
        // 菜单尚未加载，无法按权限校验目标；只放行本应用内路径，进入后照常经过下面的权限检查。
        return (
          decodeInAppPath(to.query.redirect) ||
          userStore.userInfo?.homePath ||
          preferences.app.defaultHomePath
        );
      }
      return true;
    }

    // accessToken 检查
    if (!accessStore.accessToken) {
      // 明确声明忽略权限访问权限，则可以访问
      if (to.meta.ignoreAccess) {
        return true;
      }

      // 没有访问权限，跳转登录页面
      if (to.fullPath !== LOGIN_PATH) {
        return {
          path: LOGIN_PATH,
          // 如不需要，直接删除 query
          query:
            to.fullPath === preferences.app.defaultHomePath
              ? {}
              : { redirect: encodeURIComponent(to.fullPath) },
          // 携带当前跳转的页面，登录后重新跳转该页面
          replace: true,
        };
      }
      return to;
    }

    // 是否已经生成过动态路由
    if (accessStore.isAccessChecked) {
      const forced = forcedProfileRoute(userStore.userInfo, to.path);
      if (forced) {
        return forced;
      }
      if (
        to.path === preferences.app.defaultHomePath &&
        !canOpenPage(router, to.fullPath, accessStore.accessRoutes)
      ) {
        const homePath = resolveAccessibleHomePath(
          router,
          accessStore.accessMenus,
          accessStore.accessRoutes,
          userStore.userInfo?.homePath,
          preferences.app.defaultHomePath,
        );
        return { path: homePath, replace: true };
      }
      return true;
    }

    // 生成路由表
    // 当前登录用户拥有的角色标识列表
    // Persisted button codes may predate new grants or revocations. Refresh them
    // together with the menu rebuild, once per application initialization.
    const [userInfo, accessCodes] = await Promise.all([
      userStore.userInfo || authStore.fetchUserInfo(),
      getAccessCodesApi(),
    ]);
    accessStore.setAccessCodes(accessCodes);
    // 按用户所在租户应用品牌，再应用账号的偏好设置，不阻塞进入页面。
    void loadAccountPreferences(userInfo.tenantId);
    const userRoles = userInfo.roles ?? [];

    // 生成菜单和路由
    const { accessibleMenus, accessibleRoutes } = await generateAccess({
      roles: userRoles,
      router,
      // 则会在菜单中显示，但是访问会被重定向到403
      routes: accessRoutes,
    });

    // 保存菜单信息和路由信息
    accessStore.setAccessMenus(accessibleMenus);
    accessStore.setAccessRoutes(accessibleRoutes);
    accessStore.setIsAccessChecked(true);
    const homePath = resolveAccessibleHomePath(
      router,
      accessibleMenus,
      accessibleRoutes,
      userInfo.homePath,
      preferences.app.defaultHomePath,
    );
    userStore.setUserInfo({ ...userInfo, homePath });
    const forced = forcedProfileRoute(userInfo, to.path);
    if (forced) {
      return forced;
    }
    const redirectPath = from.query.redirect
      ? resolveLoginRedirect(router, from.query.redirect, homePath, accessibleRoutes)
      : to.path === preferences.app.defaultHomePath || to.path === userInfo.homePath
        ? homePath
        : to.fullPath;

    return {
      ...router.resolve(redirectPath),
      replace: true,
    };
  });
}

/**
 * 项目守卫配置
 * @param router
 */
function createRouterGuard(router: Router) {
  /** 通用 */
  setupCommonGuard(router);
  /** 权限访问 */
  setupAccessGuard(router);
}

export { createRouterGuard };
