/** 字典类型编码：小写字母开头，只含小写字母、数字和下划线，最长 64 位；与服务端规则一致。 */
export const DICT_TYPE_CODE_PATTERN = /^[a-z][a-z0-9_]{0,63}$/;

/** 这个前缀开头的编码只给平台字典用，租户不能新建，也就覆盖不了这些平台字典；与服务端规则一致。 */
export const PLATFORM_DICT_TYPE_PREFIX = 'sys_';

export function isPlatformDictType(type: string): boolean {
  return type.startsWith(PLATFORM_DICT_TYPE_PREFIX);
}
