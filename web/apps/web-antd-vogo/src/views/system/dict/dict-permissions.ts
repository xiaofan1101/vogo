export interface DictTypeFlags {
  inherited?: boolean;
  isBuiltin?: boolean;
}

export interface DictItemListFlags {
  builtin?: boolean;
  inherited?: boolean;
}

/** 继承的平台字典只读，也不在本租户导出；内置字典被页面按固定值使用，不能删除、改编码或停用。与后端校验一致。 */
export function dictTypeActions(record: DictTypeFlags) {
  const own = !record.inherited;
  const changeable = own && !record.isBuiltin;
  return { delete: changeable, edit: own, editCode: changeable, export: own, toggle: changeable };
}

/** 内置字典的字典项只能改显示（名称、排序、样式）；继承的平台字典项只读。 */
export function dictItemActions(list: DictItemListFlags) {
  const own = !list.inherited;
  const changeable = own && !list.builtin;
  return {
    add: changeable,
    delete: changeable,
    edit: own,
    editValue: changeable,
    toggle: changeable,
  };
}
