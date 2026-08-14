import type { BasicUserInfo } from '@vben-core/typings';

/** 用户信息 */
interface UserInfo extends BasicUserInfo {
  /**
   * 用户描述
   */
  desc: string;
  /**
   * 首页地址
   */
  homePath: string;

  /**
   * 当前登录租户 ID；default 表示平台租户
   */
  tenantId: string;

  /**
   * accessToken
   */
  token: string;
}

export type { UserInfo };
