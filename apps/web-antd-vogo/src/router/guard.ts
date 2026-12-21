import type { Router } from 'vue-router';

import { LOGIN_PATH } from '@vben/constants';
import { preferences } from '@vben/preferences';
import { useAccessStore, useUserStore } from '@vben/stores';
import { startProgress, stopProgress } from '@vben/utils';

import { getAccessCodesApi } from '#/api/core/auth';
import { getUserInfoApi } from '#/api/core/user';
import { loadAccountPreferences } from '#/composables/account-preferences';
import { accessRoutes, coreRouteNames } from '#/router/routes';
import { adminBrowser } from '#/utils/browser-session';

import { generateAccess } from './access';
import { accountSetupRoute } from './account-setup';
import {
  canOpenPage,
  decodeInAppPath,
  resolveAccessibleHomePath,
  resolveLoginRedirect,
} from './login-landing';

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
      void startProgress();
    }
    return true;
  });

  router.afterEach((to) => {
    // 记录页面是否加载,如果已经加载，后续的页面切换动画等效果不在重复执行

    loadedPaths.add(to.path);

    // 关闭页面加载进度条
    if (preferences.transition.progress) {
      void stopProgress();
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

    // 基本路由，这些路由不需要进入权限拦截
    if (coreRouteNames.includes(to.name)) {
      if (to.path === LOGIN_PATH && accessStore.browserSession) {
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

    // CSRF Cookie 只提示是否需要恢复会话，服务端重新核对用户和权限。
    if (!accessStore.browserSession) {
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
      const forced = accountSetupRoute(userStore.userInfo, to.path);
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

    // 刷新页面时按同一个会话重新读取资料、权限和菜单。切换账号后停止这次导航。
    const current = adminBrowser.capture();
    const [userInfo, accessCodes] = await Promise.all([
      userStore.userInfo || getUserInfoApi(),
      getAccessCodesApi(),
    ]);
    if (!current()) return false;
    // 按用户所在租户应用品牌，再应用账号的偏好设置。要等它完成再取菜单：
    // 内置菜单标题由后端按请求语言返回，账号存的语言与登录页不同时，菜单要按账号的语言取。
    await loadAccountPreferences(userInfo.tenantId);
    if (!current()) return false;
    const userRoles = userInfo.roles ?? [];

    // 生成菜单和路由
    const { accessibleMenus, accessibleRoutes } = await generateAccess({
      roles: userRoles,
      router,
      // 则会在菜单中显示，但是访问会被重定向到403
      routes: accessRoutes,
    });

    if (!current()) return false;
    accessStore.setAccessCodes(accessCodes);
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
    const forced = accountSetupRoute(userInfo, to.path);
    if (forced) {
      return forced;
    }
    const isHomeRequest =
      to.path === preferences.app.defaultHomePath || to.path === userInfo.homePath;
    const fallbackPath = isHomeRequest ? homePath : to.fullPath;
    const redirectPath = from.query.redirect
      ? resolveLoginRedirect(router, from.query.redirect, homePath, accessibleRoutes)
      : fallbackPath;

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
