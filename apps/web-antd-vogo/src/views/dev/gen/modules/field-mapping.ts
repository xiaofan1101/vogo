import type { TreeSelectProps } from 'ant-design-vue';

import type { VisualField } from './field-library';

import type { GenApi } from '#/api/dev/gen';
import type { MenuApi } from '#/api/system/menu';

import { normalizeColumn } from './column-rules';
import {
  controls,
  controlTypes,
  defaultProps,
  inferControl,
  isManagedColumn,
  queryModeFor,
  storage,
} from './controls';
import { snakeToCamel, snakeToPascal } from './field-library';

// 可视化建表在表结构、已保存的生成配置和页面字段之间来回转换；都是纯函数，不读页面状态。

export function buildMenuTreeData(list: MenuApi.Item[]): TreeSelectProps['treeData'] {
  return list
    .filter((item) => item.type !== 2)
    .map((item) => ({
      children: item.children?.length ? buildMenuTreeData(item.children) : undefined,
      key: item.id,
      title: item.title || item.name,
      value: item.id,
    }));
}

export function findFirstMenuId(list: MenuApi.Item[]): string | undefined {
  for (const item of list) {
    if (item.type !== 2) return item.id;
    const childId = item.children?.length ? findFirstMenuId(item.children) : undefined;
    if (childId) return childId;
  }
  return undefined;
}

export function inferModuleName(tableName: string) {
  const prefix = tableName.split('_')[0] || '';
  const prefixMap: Record<string, string> = {
    admin: 'system',
    cms: 'cms',
    gen: 'dev',
    member: 'member',
    sys: 'system',
  };
  return prefixMap[prefix] || prefix || 'system';
}

export function tableColumnToField(column: GenApi.ColumnItem, genType = 10): VisualField {
  const { name, sqlType } = column;
  const formMode = inferControl(column, genType);
  const managed = column.isPrimary || isManagedColumn(name);
  const editable =
    !managed && (formMode !== 'Select' || (!column.isNullable && !column.hasDefault));
  const wide = ['InputEditor', 'InputTextarea', 'PidTreeSelect'].includes(formMode);
  const listed = managed
    ? name === 'id'
    : !wide && !['Json', 'UploadFile', 'UploadFiles'].includes(formMode);
  const queryWhere = queryModeFor(formMode);
  return {
    id: 0,
    name,
    sqlType,
    dataType: column.type,
    dc: column.comment || name,
    defaultValue: null,
    hasDefault: !!column.hasDefault,
    extra: '',
    ...controlTypes(column, formMode),
    goName: snakeToPascal(name),
    tsName: snakeToCamel(name),
    formMode,
    formRole: 'none',
    formGridSpan: wide ? 2 : 1,
    props: defaultProps(column, formMode),
    index: column.isPrimary ? 'PRI' : column.index,
    isEdit: editable,
    isList: listed,
    isExport: listed || name === 'created_at',
    isSort: name === 'id',
    isPrimary: column.isPrimary,
    isQuery: !managed && !!queryWhere,
    isAllowNull: column.isNullable ? 'YES' : 'NO',
    length: column.length,
    queryWhere,
    dictType: formMode === 'Select' ? 'sys_common_status' : '',
    refTable:
      controls[formMode]?.source === 'attachment' ? 'sys_attachment' : (column.refTable ?? ''),
    required: editable && !column.isNullable && name !== 'sort',
    unique: false,
    width: 0,
    align: !managed && ['InputDecimal', 'InputNumber'].includes(formMode) ? 'right' : 'left',
  };
}

export function masterColumnToField(
  column: GenApi.MasterColumn,
  genType = 10,
  previous?: GenApi.MasterColumn,
): VisualField {
  const field = { ...column, sourceColumn: column };
  normalizeColumn(field, genType, previous);
  return field;
}

export function fieldsToMasterColumns(fields: VisualField[]): GenApi.MasterColumn[] {
  let lastId = Math.max(0, ...fields.map((field) => field.id));
  return fields.map(({ sourceColumn, ...field }) => {
    const { name, sqlType, goName, tsName } = sourceColumn ?? field;
    return {
      ...field,
      id: field.id || ++lastId,
      name,
      sqlType,
      goName,
      tsName,
      props: { ...field.props },
      isEdit: field.isEdit && !isManagedColumn(name),
      ...controlTypes({ name, sqlType }, field.formMode),
    };
  });
}

// 保留设计顺序、用户设置和稳定行键，重读元数据，删除的列丢弃，新增的列追加。
export function syncTableFields(fields: VisualField[], columns: GenApi.ColumnItem[], genType = 10) {
  const remaining = new Map(columns.map((column) => [column.name, column]));
  const synced: VisualField[] = [];
  for (const old of fieldsToMasterColumns(fields)) {
    const column = remaining.get(old.name);
    if (!column) continue;
    remaining.delete(old.name);
    const fresh = tableColumnToField(column, genType);
    const sameKind = storage(old).kind === storage(fresh).kind;
    const next = {
      ...old,
      dataType: column.type,
      sqlType: column.sqlType,
      length: column.length,
      isPrimary: column.isPrimary,
      isAllowNull: fresh.isAllowNull,
      hasDefault: fresh.hasDefault,
      defaultValue: fresh.defaultValue,
      index: fresh.index,
      refTable: sameKind ? old.refTable || fresh.refTable : fresh.refTable,
    };
    synced.push(masterColumnToField(next, genType, old));
  }
  for (const column of remaining.values()) synced.push(tableColumnToField(column, genType));
  return synced;
}
