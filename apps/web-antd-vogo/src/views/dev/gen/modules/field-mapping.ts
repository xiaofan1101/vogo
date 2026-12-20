import type { TreeSelectProps } from 'ant-design-vue';

import type { DesignTypeConfig, VisualField } from './field-library';

import type { GenApi } from '#/api/dev/gen';
import type { MenuApi } from '#/api/system/menu';

import { isManagedColumn, isReferenceCandidate } from './column-rules';
import {
  defaultFormProps,
  defaultTableProps,
  designTypes,
  guessDesignType,
  snakeToCamel,
  snakeToPascal,
} from './field-library';
import { queryModeFor } from './query-modes';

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

export function tableColumnToField(column: GenApi.ColumnItem): VisualField {
  const designType = guessDesignType(column.sqlType, column.name);
  const config = (designTypes.value[designType] || designTypes.value.string) as DesignTypeConfig;
  const goType = column.goType || config.defaultGoType;
  const queryWhere = queryModeFor(goType, column.sqlType);
  return {
    comment: column.comment || column.name,
    dbType: column.sqlType,
    defaultValue: '',
    designType,
    goType,
    index: column.index,
    isEdit: column.isPrimary || isManagedColumn(column.name) ? 0 : 1,
    isList: isManagedColumn(column.name) && column.name !== 'id' ? 0 : 1,
    isPk: column.isPrimary ? 1 : 0,
    isQuery: column.isPrimary || isManagedColumn(column.name) || !queryWhere ? 0 : 1,
    isRequired: column.isNullable || isManagedColumn(column.name) || column.name === 'sort' ? 0 : 1,
    length: column.length,
    name: column.name,
    nullable: column.isNullable,
    queryWhere,
    tsType: column.tsType || config.defaultTsType,
    _formProps: defaultFormProps(designType),
    _tableProps: defaultTableProps(designType),
  };
}

/** 同步数据库结构时按列名合并，保留历史配置和面板上尚未保存的修改。 */
export function syncTableFields(
  fields: VisualField[],
  columns: GenApi.ColumnItem[],
): VisualField[] {
  const remaining = new Map(columns.map((column) => [column.name, column]));
  const synced: VisualField[] = [];
  // 先按设计器顺序更新还存在的字段，再按表结构顺序追加新列。
  for (const [index, previous] of fieldsToMasterColumns(fields).entries()) {
    const column = remaining.get(previous.name);
    if (!column) continue;
    remaining.delete(previous.name);
    synced.push(
      masterColumnToField(
        {
          ...previous,
          dataType: column.type,
          sqlType: column.sqlType,
          length: column.length,
          isAllowNull: column.isNullable ? 'YES' : 'NO',
          isPrimary: column.isPrimary,
          index: column.isPrimary ? 'PRI' : column.index,
          goType: column.goType,
          tsType: column.tsType,
          refTable: isReferenceCandidate(column) ? previous.refTable : '',
        },
        fields[index],
      ),
    );
  }
  for (const column of remaining.values()) synced.push(tableColumnToField(column));
  return synced;
}

export function masterColumnToField(
  column: GenApi.MasterColumn,
  visual?: GenApi.VisualFieldOptions,
): VisualField {
  // TreeSelect 等模式在设计器中按列类型展示，但仍有固定列、占位符等可视化属性。
  // 同一模式也可以对应多种设计类型，例如本地下拉和远程下拉。
  const inferredType = formModeToDesignType(column.formMode, column.sqlType, column.name);
  const matchingVisual =
    visual &&
    (visual.designType === inferredType ||
      designTypeToFormMode(visual.designType) === column.formMode)
      ? visual
      : undefined;
  const designType = matchingVisual?.designType ?? inferredType;
  const config = (designTypes.value[designType] || designTypes.value.string) as DesignTypeConfig;
  const goType = column.goType || config.defaultGoType;
  const queryWhere = queryModeFor(goType, column.sqlType, column.queryWhere ?? '');
  return {
    sourceColumn: column,
    comment: column.dc || column.name,
    dbType: column.sqlType,
    defaultValue: String(column.defaultValue ?? ''),
    designType,
    extra: column.extra,
    goType,
    index: column.index,
    isEdit: column.isEdit && !isManagedColumn(column.name) ? 1 : 0,
    isList: column.isList ? 1 : 0,
    isPk: column.isPrimary ? 1 : 0,
    isQuery: column.isQuery && queryWhere ? 1 : 0,
    isRequired: column.required ? 1 : 0,
    length: column.length,
    name: column.name,
    nullable: column.isAllowNull === 'YES',
    queryWhere,
    refTable: column.refTable,
    tsType: column.tsType || config.defaultTsType,
    _formProps: {
      ...defaultFormProps(designType),
      ...matchingVisual?._formProps,
      span: column.formGridSpan,
    },
    _tableProps: {
      ...defaultTableProps(designType),
      ...matchingVisual?._tableProps,
      width: column.width || undefined,
    },
  };
}

export function fieldsToMasterColumns(fields: VisualField[]): GenApi.MasterColumn[] {
  // 普通配置页以 id 作为行键。插入或拖动字段时，新行不能占用原列的 id。
  let lastId = 0;
  for (const field of fields) lastId = Math.max(lastId, field.sourceColumn?.id ?? 0);
  return fields.map((field) => {
    const saved = field.sourceColumn;
    const tableProps = field._tableProps || {};
    const source = saved ?? field;
    const queryWhere = queryModeFor(
      source.goType,
      saved?.sqlType ?? field.dbType,
      field.queryWhere,
    );
    const edited = {
      formGridSpan: Number(field._formProps?.span ?? 1),
      isEdit: field.isEdit === 1 && !isManagedColumn(source.name),
      refTable: isReferenceCandidate(source) ? (field.refTable ?? '') : '',
      isList: field.isList === 1,
      isQuery: field.isQuery === 1 && !!queryWhere,
      queryWhere,
      required: field.isRequired === 1,
      // 0 交给生成器按字段类型设置列宽。
      width: Number(tableProps.width || 0),
    };

    if (saved) {
      // 多种控件可能映射到同一个面板选项。只在用户修改后才反向转换。
      const column = { ...saved, ...edited };
      if (field.comment !== (saved.dc || saved.name)) column.dc = field.comment || saved.name;
      if (field.designType !== formModeToDesignType(saved.formMode, saved.sqlType, saved.name))
        column.formMode = designTypeToFormMode(field.designType);
      return column;
    }

    const length = field.length ?? 0;
    return {
      ...edited,
      align: typeof tableProps.align === 'string' && tableProps.align ? tableProps.align : 'left',
      dataType: field.dbType.split('(')[0] || field.dbType,
      dc: field.comment || field.name,
      defaultValue: field.defaultValue || null,
      dictType: 0,
      extra: field.extra || '',
      formMode: designTypeToFormMode(field.designType),
      formRole: 'none',
      goName: snakeToPascal(field.name),
      goType: field.goType,
      id: ++lastId,
      index: field.isPk ? 'PRI' : field.index || '',
      isPrimary: field.isPk === 1,
      isAllowNull: field.nullable === false || field.isRequired ? 'NO' : 'YES',
      isExport: edited.isList,
      isSort: false,
      length: length > 0 ? length : parseSqlLength(field.dbType),
      name: field.name,
      sqlType: field.dbType,
      tsName: snakeToCamel(field.name),
      tsType: field.tsType,
      unique: false,
    };
  });
}

export function formModeToDesignType(formMode: string, dbType: string, columnName: string) {
  const map: Record<string, string> = {
    Checkbox: 'checkbox',
    Date: 'date',
    Input: 'string',
    InputEditor: 'editor',
    InputNumber: 'number',
    InputTextarea: 'textarea',
    Radio: 'radio',
    Select: 'select',
    SelectMultiple: 'selects',
    Switch: 'switch',
    Time: dbType === 'date' ? 'date' : 'datetime',
    UploadFile: 'file',
    UploadFiles: 'files',
    UploadImage: 'image',
    UploadImages: 'images',
  };
  return map[formMode] || guessDesignType(dbType, columnName);
}

export function designTypeToFormMode(designType: string) {
  const map: Record<string, string> = {
    checkbox: 'Checkbox',
    color: 'Input',
    date: 'Date',
    datetime: 'Time',
    editor: 'InputEditor',
    file: 'UploadFile',
    files: 'UploadFiles',
    icon: 'Input',
    image: 'UploadImage',
    images: 'UploadImages',
    number: 'InputNumber',
    radio: 'Radio',
    remoteSelect: 'Select',
    remoteSelects: 'SelectMultiple',
    select: 'Select',
    selects: 'SelectMultiple',
    string: 'Input',
    switch: 'Switch',
    textarea: 'InputTextarea',
  };
  return map[designType] || 'Input';
}

export function parseSqlLength(sqlType: string) {
  const match = sqlType.match(/\((\d+)/);
  return match?.[1] ? Number(match[1]) : 0;
}
