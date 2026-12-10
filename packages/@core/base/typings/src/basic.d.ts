interface BasicOption {
  label: string;
  value: string;
}

type SelectOption = BasicOption;

type TabOption = BasicOption;

interface BasicUserInfo {
  [key: string]: any;
  /**
   * 头像
   */
  avatar: string;
  /**
   * 是否必须先修改初始密码
   */
  mustChangePassword?: boolean;
  /** 本地密码超过有效天数，需要先修改密码 */
  passwordExpired?: boolean;
  /**
   * 租户要求开启二次验证而账号尚未绑定：只能先去个人中心绑定
   */
  mfaSetupRequired?: boolean;
  /**
   * 用户昵称
   */
  realName: string;
  /**
   * 用户角色
   */
  roles?: string[];
  /**
   * 用户id
   */
  userId: string;
  /**
   * 用户名
   */
  username: string;
}

type ClassType =
  | Array<ClassType>
  | boolean
  | null
  | object
  | string
  | undefined;

export type { BasicOption, BasicUserInfo, ClassType, SelectOption, TabOption };
