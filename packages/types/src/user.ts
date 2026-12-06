import type { BasicUserInfo } from '@vben-core/typings';

/** 用户信息 */
interface UserInfo extends BasicUserInfo {
  /**
   * 头像签名地址的过期时间（Unix 秒）；头像地址有时效时由应用在过期前重新读取用户信息
   */
  avatarExpiresAt?: number;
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
