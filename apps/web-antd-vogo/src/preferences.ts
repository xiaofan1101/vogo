import { defineOverridesPreferences } from '@vben/preferences';

/**
 * @description 项目配置文件
 * 只需要覆盖项目中的一部分配置，不需要的配置不用覆盖，会自动使用默认配置
 * 已保存的用户偏好优先；修改默认值后，可在偏好设置中切换对应选项。
 */
export const overridesPreferences = defineOverridesPreferences({
  // overrides
  app: {
    // 菜单和路由按后端下发的权限生成。
    accessMode: 'backend',
    // 默认头像和 logo 用本地资源（public 目录，随部署路径前缀），不从第三方 CDN 加载。
    defaultAvatar: `${import.meta.env.BASE_URL}avatar.svg`,
    defaultHomePath: '/analytics',
    name: import.meta.env.VITE_APP_TITLE,
    // 账号没选过时区时跟随本机时区；选过的时区随偏好设置保存到账号（见 composables/account-timezone.ts）。
    timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
  },
  // 登录页版权栏的内置值；读到租户品牌后由 applyTenantBrand 换成租户的版权所有方和备案号。
  copyright: {
    companyName: import.meta.env.VITE_APP_TITLE,
    companySiteLink: '',
    date: String(new Date().getFullYear()),
    icp: '',
    icpLink: '',
  },
  logo: {
    source: `${import.meta.env.BASE_URL}logo.svg`,
  },
  theme: {
    mode: 'auto',
  },
});
