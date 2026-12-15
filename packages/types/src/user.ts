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
   * 租户在恢复数据（维护中，只能查看、不能修改）的原因：restore 恢复回原租户，member_restore 从备份恢复会员资料；
   * 不在维护中时为空
   */
  tenantMaintenanceReason?: string;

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
