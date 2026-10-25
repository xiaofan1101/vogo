/** 字典类型编码：小写字母开头，只含小写字母、数字和下划线，最长 64 位；与服务端规则一致。 */
export const DICT_TYPE_CODE_PATTERN = /^[a-z][a-z0-9_]{0,63}$/;
