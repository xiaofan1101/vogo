import type { GenApi } from '#/api/dev/gen';

import { $t } from '#/locales';

type Column = Pick<GenApi.MasterColumn, 'name' | 'sqlType'> & {
  length?: number;
  refTable?: string;
};
type Source = '' | 'attachment' | 'dict' | 'json' | 'parent' | 'reference' | 'tree';

const text = ['=', '!=', 'IN', 'NOT IN', 'LIKE', 'LIKE %...%'];
const numbers = ['=', '!=', '>', '>=', '<', '<=', 'IN', 'NOT IN', 'BETWEEN'];
const choices = ['=', 'IN'];
const intTypes = ['smallint', 'integer'];
const dictTypes = ['varchar', ...intTypes];
const textTypes = ['varchar', 'text'];

function control(types: string[], queries: string[], source: Source, ...props: string[]) {
  return {
    types,
    queries,
    source,
    props: ['disabled', ...(source === 'json' ? [] : ['fixed']), ...props],
  };
}

// 与 generator.Controls 按物理列类型、控件属性和查询方式逐项比对。
export const controls: Record<string, ReturnType<typeof control>> = {
  Input: control(textTypes, text, '', 'placeholder'),
  InputNumber: control([...intTypes, 'bigint'], numbers, '', 'placeholder', 'min', 'max'),
  InputDecimal: control(['numeric'], numbers, '', 'placeholder', 'min', 'max', 'precision'),
  InputTextarea: control(textTypes, text, '', 'placeholder', 'rows'),
  InputEditor: control(['text'], [], '', 'placeholder'),
  Icon: control(['varchar'], ['='], '', 'placeholder'),
  Color: control(['varchar'], ['='], '', 'placeholder'),
  Switch: control(['boolean', ...intTypes], ['='], '', 'checked-value', 'unchecked-value'),
  Rate: control(intTypes, numbers, '', 'count'),
  Date: control(['date'], ['BETWEEN'], '', 'placeholder'),
  DateTime: control(['timestamp', 'timestamptz'], ['BETWEEN'], '', 'placeholder'),
  Select: control(dictTypes, choices, 'dict', 'placeholder'),
  Radio: control(dictTypes, choices, 'dict'),
  SelectMultiple: control(['jsonb'], ['?|'], 'dict', 'placeholder'),
  Checkbox: control(['jsonb'], ['?|'], 'dict'),
  Reference: control(['bigint'], choices, 'reference', 'placeholder'),
  ReferenceMultiple: control(['jsonb'], ['?|'], 'reference', 'placeholder'),
  TreeSelect: control(['bigint'], ['='], 'tree', 'placeholder'),
  Cascader: control(['bigint'], ['='], 'tree', 'placeholder'),
  PidTreeSelect: control(['bigint'], ['='], 'parent', 'placeholder'),
  UploadImage: control(['bigint'], [], 'attachment', 'accept'),
  UploadImages: control(['jsonb'], [], 'attachment', 'accept', 'limit'),
  UploadFile: control(['bigint'], [], 'attachment', 'accept'),
  UploadFiles: control(['jsonb'], [], 'attachment', 'accept', 'limit'),
  Json: control(['jsonb'], [], 'json', 'placeholder'),
};

const managed = new Set([
  'created_at',
  'created_by',
  'delete_batch_id',
  'deleted_at',
  'deleted_by',
  'id',
  'tenant_id',
  'updated_at',
  'updated_by',
]);

export function isManagedColumn(name: string) {
  return managed.has(name);
}

const sqlNames: Record<string, string> = {
  'character varying': 'varchar',
  'timestamp with time zone': 'timestamptz',
  'timestamp without time zone': 'timestamp',
  int8: 'bigint',
  int4: 'integer',
  int: 'integer',
  int2: 'smallint',
  bool: 'boolean',
  decimal: 'numeric',
};
export function storage(column: Column) {
  const parts = /^([a-z ]+?|int[248])(?:\((\d+)(?:,\s*(\d+))?\))?$/.exec(
    column.sqlType.trim().toLowerCase(),
  );
  const raw = parts?.[1] ?? '';
  const kind = sqlNames[raw] ?? raw;
  return {
    kind,
    size: Number(parts?.[2] ?? (kind === 'varchar' ? column.length : 0) ?? 0),
    scale: Number(parts?.[3] ?? 0),
  };
}

export function allowedControls(column: Column, genType: number) {
  const { kind, size, scale } = storage(column);
  return Object.keys(controls).filter((mode) => {
    const spec = controls[mode];
    if (!spec?.types.includes(kind) || (isManagedColumn(column.name) && spec.source)) return false;
    if (column.name === 'sort')
      return mode === 'InputNumber' && (kind === 'integer' || kind === 'smallint');
    if (mode === 'Color') return !size || size >= 7;
    if (mode === 'InputDecimal') return size > 0 && size <= 1000 && scale <= size;
    return (
      mode !== 'PidTreeSelect' || (genType === 11 && ['parent_id', 'pid'].includes(column.name))
    );
  });
}

export function controlOptions(
  column: GenApi.MasterColumn,
  genType: number,
  labels: GenApi.SelectOption[],
) {
  // 父级列只在树形配置中指定，避免同一张表出现多个父级控件。
  return allowedControls(column, genType)
    .filter((mode) => (mode === 'PidTreeSelect') === (column.formMode === 'PidTreeSelect'))
    .map((value) => ({
      value,
      label: controlLabel(value, labels),
    }));
}
export function controlLabel(mode: string, labels: GenApi.SelectOption[]) {
  return labels.find((option) => option.value === mode)?.label ?? mode;
}

const formRoles: Record<string, GenApi.FormRole[]> = {
  Input: ['email', 'ip', 'phone', 'idCard', 'num', 'amount'],
  InputNumber: ['num', 'amount'],
  InputDecimal: ['amount'],
};

export function allowsFormRole(column: GenApi.MasterColumn, role: number | string) {
  return (
    role === 'none' ||
    (column.name !== 'sort' &&
      column.isEdit &&
      !!formRoles[column.formMode]?.some((item) => item === role))
  );
}

export function formRoleOptions(column: GenApi.MasterColumn, options: GenApi.SelectOption[]) {
  return options.filter(({ value }) => allowsFormRole(column, value));
}

export function inferControl(column: Column, genType: number) {
  const { name, refTable } = column;
  const { kind, size } = storage(column);
  switch (kind) {
    case 'varchar':
    case 'text': {
      if (kind === 'text' && /content|body/.test(name)) return 'InputEditor';
      if (kind === 'text' || name === 'remark' || size > 500) return 'InputTextarea';
      if (name === 'icon') return 'Icon';
      if (name === 'color' && (!size || size >= 7)) return 'Color';
      return 'Input';
    }
    case 'integer':
    case 'smallint': {
      return name.includes('status') ? 'Select' : 'InputNumber';
    }
    case 'bigint': {
      if (isManagedColumn(name)) return 'InputNumber';
      if (allowedControls(column, genType).includes('PidTreeSelect')) return 'PidTreeSelect';
      if (refTable && refTable !== 'sys_attachment' && refTable !== '-') return 'Reference';
      if (refTable !== '-') {
        if (/image|avatar|logo|cover/.test(name)) return 'UploadImage';
        if (refTable === 'sys_attachment' || /file|attach/.test(name)) return 'UploadFile';
      }
      return 'InputNumber';
    }
    case 'boolean': {
      return 'Switch';
    }
    case 'date': {
      return 'Date';
    }
    case 'timestamp':
    case 'timestamptz': {
      return 'DateTime';
    }
    case 'numeric': {
      return 'InputDecimal';
    }
    case 'jsonb': {
      if (/image|avatar|logo/.test(name)) return 'UploadImages';
      if (/file|attach/.test(name)) return 'UploadFiles';
      return 'Json';
    }
    default: {
      return '';
    }
  }
}

export function controlTypes(column: Column, mode: string) {
  const { kind } = storage(column);
  switch (kind) {
    case 'bigint': {
      return { goType: 'int64', tsType: 'string' };
    }
    case 'integer':
    case 'smallint': {
      return { goType: 'int', tsType: 'number' };
    }
    case 'boolean': {
      return { goType: 'bool', tsType: 'boolean' };
    }
    case 'date':
    case 'timestamp':
    case 'timestamptz': {
      return { goType: '*gtime.Time', tsType: 'string' };
    }
    case 'jsonb': {
      return mode === 'Json'
        ? { goType: '*gjson.Json', tsType: 'unknown' }
        : { goType: '[]string', tsType: 'string[]' };
    }
    default: {
      return { goType: 'string', tsType: 'string' };
    }
  }
}

export function defaultProps(column: Column, mode: string): GenApi.ControlProps {
  switch (mode) {
    case 'InputDecimal': {
      return { precision: storage(column).scale };
    }
    case 'InputTextarea': {
      return { rows: 4 };
    }
    case 'Rate': {
      return { count: 5 };
    }
    case 'UploadImages':
    case 'UploadFiles': {
      return { limit: 5 };
    }
    case 'Switch': {
      return storage(column).kind === 'boolean'
        ? { 'checked-value': true, 'unchecked-value': false }
        : {};
    }
    default: {
      return {};
    }
  }
}

export function queryModes(mode: string) {
  return controls[mode]?.queries ?? [];
}
export function queryModeFor(mode: string, selected?: string) {
  const modes = queryModes(mode);
  const value = selected === '' ? '=' : selected;
  if (value && modes.includes(value)) return value;
  return modes.includes('LIKE %...%') ? 'LIKE %...%' : (modes[0] ?? '');
}
export function queryOptions(mode: string, options: GenApi.SelectOption[]) {
  const labels: Record<string, string> = {
    '=': $t('dev.texts.equals'),
    'LIKE %...%': $t('dev.texts.contains'),
    BETWEEN: $t('dev.texts.range'),
    '>': $t('dev.texts.greaterThan'),
    '<': $t('dev.texts.lessThan'),
    '?|': $t('dev.texts.containsAny'),
  };
  return queryModes(mode).map((value) => ({
    value,
    label: labels[value] ?? options.find((item) => item.value === value)?.label ?? value,
  }));
}
