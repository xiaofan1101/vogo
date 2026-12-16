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
   * 维护范围（维护中只能查看、不能修改）：tenant 平台给这个租户单独设的维护，platform 平台整体维护；不在维护中时为空
   */
  tenantMaintenance?: string;

  /**
   * 租户进入维护的时间，不在维护中时为空
   */
  tenantMaintenanceStartedAt?: string;

  /**
   * accessToken
   */
  token: string;
}

export type { UserInfo };
