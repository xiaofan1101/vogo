import { computed } from 'vue';

import { $t } from '#/locales';
export type VisualFieldFlag = 0 | 1;

export interface PropOption {
  label: string;
  value: number | string;
}

export interface PropConfig {
  defaultValue?: boolean | number | string;
  key: string;
  label: string;
  options?: PropOption[];
  placeholder?: string;
  type: 'bool' | 'input' | 'number' | 'options' | 'select' | 'switch';
}

export interface DesignTypeConfig {
  color: string;
  defaultDbType: string;
  defaultGoType: string;
  defaultTsType: string;
  form: PropConfig[];
  icon: string;
  label: string;
  table: PropConfig[];
}

export interface FieldPreset {
  comment: string;
  dbType: string;
  designType: string;
  goType: string;
  isEdit: VisualFieldFlag;
  isList: VisualFieldFlag;
  isPk: VisualFieldFlag;
  isQuery: VisualFieldFlag;
  isRequired: VisualFieldFlag;
  name: string;
  queryType: string;
  tsType: string;
  _formProps?: Record<string, unknown>;
  _tableProps?: Record<string, unknown>;
}

export interface VisualField extends FieldPreset {
  defaultValue?: string;
  extra?: string;
  index?: string;
  length?: number;
  nullable?: boolean;
  // 已保存配置里的「引用的表」，可视化模式不改它，保存时原样带回；新字段为空，由后端按推断补上。
  refTable?: string;
}

export const renderOptions = computed<PropOption[]>(() => [
  { label: $t('dev.texts.tag'), value: 'tag' },
  { label: $t('dev.texts.badge'), value: 'badge' },
  { label: $t('dev.texts.image'), value: 'image' },
  { label: $t('dev.texts.switch'), value: 'switch' },
  { label: $t('dev.texts.dateAndTime'), value: 'datetime' },
]);

export const operatorOptions = computed<PropOption[]>(() => [
  { label: $t('dev.texts.equals'), value: 'eq' },
  { label: $t('dev.texts.contains'), value: 'like' },
  { label: $t('dev.texts.range'), value: 'between' },
  { label: $t('dev.texts.greaterThan'), value: 'gt' },
  { label: $t('dev.texts.lessThan'), value: 'lt' },
]);

export const commonTableProps = computed<PropConfig[]>(() => [
  {
    key: 'width',
    label: $t('dev.texts.columnWidth'),
    placeholder: $t('dev.texts.forExample160'),
    type: 'number',
  },
  {
    key: 'fixed',
    label: $t('dev.texts.fixedColumn'),
    options: [
      { label: $t('dev.texts.left'), value: 'left' },
      { label: $t('dev.texts.right'), value: 'right' },
    ],
    type: 'select',
  },
  {
    key: 'render',
    label: $t('dev.texts.renderingMethod'),
    options: renderOptions.value,
    type: 'select',
  },
]);

export const commonFormProps = computed<PropConfig[]>(() => [
  {
    key: 'placeholder',
    label: $t('dev.texts.placeholder'),
    placeholder: $t('dev.texts.enterPlaceholderText'),
    type: 'input',
  },
  {
    key: 'span',
    label: $t('dev.texts.gridWidth'),
    options: [
      { label: $t('dev.texts.text1Column'), value: 1 },
      { label: $t('dev.texts.text2Columns'), value: 2 },
      { label: $t('dev.texts.text3Columns'), value: 3 },
      { label: $t('dev.texts.text4Columns'), value: 4 },
    ],
    type: 'select',
  },
  { key: 'disabled', label: $t('dev.texts.disabled'), type: 'switch' },
]);

export const designTypes = computed<Record<string, DesignTypeConfig>>(() => ({
  pk: {
    color: 'red',
    defaultDbType: 'bigserial',
    defaultGoType: 'int64',
    defaultTsType: 'string',
    form: commonFormProps.value,
    icon: 'lucide:key-round',
    label: $t('dev.texts.primaryKey'),
    table: commonTableProps.value,
  },
  string: {
    color: 'blue',
    defaultDbType: 'varchar(255)',
    defaultGoType: 'string',
    defaultTsType: 'string',
    form: commonFormProps.value,
    icon: 'lucide:text-cursor-input',
    label: $t('dev.texts.singleLineText'),
    table: commonTableProps.value,
  },
  number: {
    color: 'cyan',
    defaultDbType: 'integer',
    defaultGoType: 'int',
    defaultTsType: 'number',
    form: [
      ...commonFormProps.value,
      { key: 'min', label: $t('dev.texts.minimumValue'), type: 'number' },
      { key: 'max', label: $t('dev.texts.maximumValue'), type: 'number' },
      { key: 'precision', label: $t('dev.texts.decimalPlaces'), type: 'number' },
    ],
    icon: 'lucide:hash',
    label: $t('dev.texts.number'),
    table: commonTableProps.value,
  },
  textarea: {
    color: 'geekblue',
    defaultDbType: 'text',
    defaultGoType: 'string',
    defaultTsType: 'string',
    form: [
      ...commonFormProps.value,
      { key: 'rows', label: $t('dev.texts.rows'), defaultValue: 4, type: 'number' },
    ],
    icon: 'lucide:file-text',
    label: $t('dev.texts.multiLineText'),
    table: commonTableProps.value,
  },
  select: {
    color: 'purple',
    defaultDbType: 'integer',
    defaultGoType: 'int',
    defaultTsType: 'number',
    form: [
      ...commonFormProps.value,
      {
        key: 'dict-options',
        label: $t('dev.texts.optionConfiguration'),
        placeholder: $t('dev.texts.enabled1Disabled0'),
        type: 'options',
      },
    ],
    icon: 'lucide:list-filter',
    label: $t('dev.texts.singleSelect'),
    table: commonTableProps.value,
  },
  selects: {
    color: 'purple',
    defaultDbType: 'jsonb',
    defaultGoType: 'string',
    defaultTsType: 'string[]',
    form: [
      ...commonFormProps.value,
      {
        key: 'dict-options',
        label: $t('dev.texts.optionConfiguration'),
        placeholder: $t('dev.texts.optionAAOptionBB'),
        type: 'options',
      },
    ],
    icon: 'lucide:list-checks',
    label: $t('dev.texts.multipleSelect'),
    table: commonTableProps.value,
  },
  radio: {
    color: 'orange',
    defaultDbType: 'integer',
    defaultGoType: 'int',
    defaultTsType: 'number',
    form: [
      ...commonFormProps.value,
      {
        key: 'dict-options',
        label: $t('dev.texts.optionConfiguration'),
        placeholder: $t('dev.texts.male1Female2'),
        type: 'options',
      },
    ],
    icon: 'lucide:circle-dot',
    label: $t('dev.texts.radioButtons'),
    table: commonTableProps.value,
  },
  checkbox: {
    color: 'orange',
    defaultDbType: 'jsonb',
    defaultGoType: 'string',
    defaultTsType: 'string[]',
    form: [
      ...commonFormProps.value,
      {
        key: 'dict-options',
        label: $t('dev.texts.optionConfiguration'),
        placeholder: $t('dev.texts.optionAAOptionBB'),
        type: 'options',
      },
    ],
    icon: 'lucide:square-check',
    label: $t('dev.texts.checkboxes'),
    table: commonTableProps.value,
  },
  switch: {
    color: 'green',
    defaultDbType: 'boolean',
    defaultGoType: 'bool',
    defaultTsType: 'boolean',
    form: [
      ...commonFormProps.value,
      { key: 'checked-value', label: $t('dev.texts.onValue'), defaultValue: true, type: 'input' },
      {
        key: 'unchecked-value',
        label: $t('dev.texts.offValue'),
        defaultValue: false,
        type: 'input',
      },
    ],
    icon: 'lucide:toggle-left',
    label: $t('dev.texts.switch'),
    table: commonTableProps.value,
  },
  date: {
    color: 'volcano',
    defaultDbType: 'date',
    defaultGoType: 'gtime.Time',
    defaultTsType: 'string',
    form: commonFormProps.value,
    icon: 'lucide:calendar-days',
    label: $t('dev.texts.date'),
    table: commonTableProps.value,
  },
  datetime: {
    color: 'volcano',
    defaultDbType: 'timestamp',
    defaultGoType: 'gtime.Time',
    defaultTsType: 'string',
    form: commonFormProps.value,
    icon: 'lucide:calendar-clock',
    label: $t('dev.texts.dateAndTime'),
    table: commonTableProps.value,
  },
  image: {
    color: 'magenta',
    defaultDbType: 'varchar(512)',
    defaultGoType: 'string',
    defaultTsType: 'string',
    form: [
      ...commonFormProps.value,
      { key: 'limit', label: $t('dev.texts.uploadLimit'), defaultValue: 1, type: 'number' },
    ],
    icon: 'lucide:image',
    label: $t('dev.texts.singleImageUpload'),
    table: commonTableProps.value,
  },
  images: {
    color: 'magenta',
    defaultDbType: 'jsonb',
    defaultGoType: 'string',
    defaultTsType: 'string[]',
    form: [
      ...commonFormProps.value,
      { key: 'limit', label: $t('dev.texts.uploadLimit'), defaultValue: 5, type: 'number' },
    ],
    icon: 'lucide:images',
    label: $t('dev.texts.multipleImageUpload'),
    table: commonTableProps.value,
  },
  file: {
    color: 'gold',
    defaultDbType: 'varchar(512)',
    defaultGoType: 'string',
    defaultTsType: 'string',
    form: [
      ...commonFormProps.value,
      { key: 'accept', label: $t('dev.texts.fileType'), placeholder: '.pdf,.docx', type: 'input' },
    ],
    icon: 'lucide:paperclip',
    label: $t('dev.texts.singleFileUpload'),
    table: commonTableProps.value,
  },
  files: {
    color: 'gold',
    defaultDbType: 'jsonb',
    defaultGoType: 'string',
    defaultTsType: 'string[]',
    form: [
      ...commonFormProps.value,
      { key: 'limit', label: $t('dev.texts.uploadLimit'), defaultValue: 5, type: 'number' },
      { key: 'accept', label: $t('dev.texts.fileType'), placeholder: '.pdf,.docx', type: 'input' },
    ],
    icon: 'lucide:files',
    label: $t('dev.texts.multipleFileUpload'),
    table: commonTableProps.value,
  },
  editor: {
    color: 'red',
    defaultDbType: 'text',
    defaultGoType: 'string',
    defaultTsType: 'string',
    form: commonFormProps.value,
    icon: 'lucide:panel-top',
    label: $t('dev.texts.richText'),
    table: commonTableProps.value,
  },
  icon: {
    color: 'lime',
    defaultDbType: 'varchar(128)',
    defaultGoType: 'string',
    defaultTsType: 'string',
    form: commonFormProps.value,
    icon: 'lucide:icons',
    label: $t('dev.texts.iconPicker'),
    table: commonTableProps.value,
  },
  color: {
    color: 'pink',
    defaultDbType: 'varchar(32)',
    defaultGoType: 'string',
    defaultTsType: 'string',
    form: commonFormProps.value,
    icon: 'lucide:palette',
    label: $t('dev.texts.colorPicker'),
    table: commonTableProps.value,
  },
  remoteSelect: {
    color: 'processing',
    defaultDbType: 'bigint',
    defaultGoType: 'int64',
    defaultTsType: 'string',
    form: [
      ...commonFormProps.value,
      {
        key: 'remote-table',
        label: $t('dev.texts.relatedTable'),
        placeholder: $t('dev.texts.selectARelatedTable'),
        type: 'select',
      },
      {
        key: 'remote-label',
        label: $t('dev.texts.displayField'),
        placeholder: $t('dev.texts.forExampleName'),
        type: 'input',
      },
      {
        key: 'remote-value',
        label: $t('dev.texts.valueField'),
        placeholder: $t('dev.texts.forExampleId'),
        type: 'input',
      },
    ],
    icon: 'lucide:database',
    label: $t('dev.texts.remoteSingleSelect'),
    table: commonTableProps.value,
  },
  remoteSelects: {
    color: 'processing',
    defaultDbType: 'jsonb',
    defaultGoType: 'string',
    defaultTsType: 'string[]',
    form: [
      ...commonFormProps.value,
      {
        key: 'remote-table',
        label: $t('dev.texts.relatedTable'),
        placeholder: $t('dev.texts.selectARelatedTable'),
        type: 'select',
      },
      {
        key: 'remote-label',
        label: $t('dev.texts.displayField'),
        placeholder: $t('dev.texts.forExampleName'),
        type: 'input',
      },
      {
        key: 'remote-value',
        label: $t('dev.texts.valueField'),
        placeholder: $t('dev.texts.forExampleId'),
        type: 'input',
      },
    ],
    icon: 'lucide:database-zap',
    label: $t('dev.texts.remoteMultipleSelect'),
    table: commonTableProps.value,
  },
}));

export const commonFields = computed<FieldPreset[]>(() => [
  createPreset('id', $t('dev.texts.primaryKey'), 'pk', 'bigserial', {
    isEdit: 0,
    isList: 1,
    isPk: 1,
    isQuery: 0,
    isRequired: 0,
  }),
  createPreset('name', $t('dev.texts.name'), 'string', 'varchar(128)', {
    isRequired: 1,
    queryType: 'like',
  }),
  createPreset('title', $t('dev.texts.title'), 'string', 'varchar(255)', {
    isRequired: 1,
    queryType: 'like',
  }),
  createPreset('status', $t('dev.texts.status'), 'select', 'integer', {
    queryType: 'eq',
    _formProps: { 'dict-options': $t('dev.texts.enabled1Disabled0') },
  }),
  createPreset('sort', $t('dev.texts.sortOrder'), 'number', 'integer', { isQuery: 0 }),
  createPreset('remark', $t('dev.texts.remarks'), 'textarea', 'varchar(512)', {
    isList: 0,
    isQuery: 0,
  }),
]);

export const baseFields = computed<FieldPreset[]>(() => [
  createPreset('tenant_id', $t('dev.texts.tenantId'), 'string', 'varchar(32)', {
    isEdit: 0,
    isList: 0,
    isQuery: 1,
    isRequired: 1,
    queryType: 'eq',
  }),
  createPreset('parent_id', $t('dev.texts.parentId'), 'remoteSelect', 'bigint', {
    isList: 0,
    queryType: 'eq',
  }),
  createPreset('description', $t('dev.texts.description'), 'textarea', 'text', {
    isList: 0,
    isQuery: 0,
  }),
  createPreset('cover', $t('dev.texts.coverImage'), 'image', 'varchar(512)', { isQuery: 0 }),
  createPreset('content', $t('dev.texts.content'), 'editor', 'text', { isList: 0, isQuery: 0 }),
  createPreset('price', $t('dev.texts.price'), 'number', 'numeric(12,2)', { queryType: 'between' }),
]);

export const seniorFields = computed<FieldPreset[]>(() => [
  createPreset('created_at', $t('dev.texts.createdAt'), 'datetime', 'timestamp', {
    isEdit: 0,
    queryType: 'between',
    _tableProps: { width: 180 },
  }),
  createPreset('updated_at', $t('dev.texts.updatedAt'), 'datetime', 'timestamp', {
    isEdit: 0,
    isList: 0,
    isQuery: 0,
  }),
  createPreset('deleted_at', $t('dev.texts.deletedAt'), 'datetime', 'timestamp', {
    isEdit: 0,
    isList: 0,
    isQuery: 0,
  }),
  createPreset('created_by', $t('dev.texts.createdBy'), 'remoteSelect', 'bigint', {
    isEdit: 0,
    queryType: 'eq',
  }),
  createPreset('updated_by', $t('dev.texts.updatedBy'), 'remoteSelect', 'bigint', {
    isEdit: 0,
    isList: 0,
    isQuery: 0,
  }),
  createPreset('deleted_by', $t('dev.texts.deletedBy'), 'remoteSelect', 'bigint', {
    isEdit: 0,
    isList: 0,
    isQuery: 0,
  }),
]);

export function createPreset(
  name: string,
  comment: string,
  designType: string,
  dbType: string,
  overrides: Partial<FieldPreset> = {},
): FieldPreset {
  const config = designTypes.value[designType] || designTypes.value.string;
  return {
    comment,
    dbType,
    designType,
    goType: config?.defaultGoType || 'string',
    isEdit: overrides.isEdit ?? 1,
    isList: overrides.isList ?? 1,
    isPk: overrides.isPk ?? 0,
    isQuery: overrides.isQuery ?? 1,
    isRequired: overrides.isRequired ?? 0,
    name,
    queryType: overrides.queryType || guessQueryType(dbType),
    tsType: config?.defaultTsType || 'string',
    _formProps: overrides._formProps || defaultFormProps(designType),
    _tableProps: overrides._tableProps || defaultTableProps(designType),
  };
}

export function createFieldFromPreset(preset: FieldPreset, usedNames: Set<string>): VisualField {
  let name = preset.name;
  let index = 2;
  while (usedNames.has(name)) {
    name = `${preset.name}_${index}`;
    index += 1;
  }
  return {
    ...preset,
    defaultValue: preset.isPk ? undefined : '',
    name,
    nullable: preset.isRequired !== 1,
    _formProps: { ...preset._formProps },
    _tableProps: { ...preset._tableProps },
  };
}

export function defaultFormProps(designType: string): Record<string, unknown> {
  return buildDefaultProps(designTypes.value[designType]?.form || commonFormProps.value);
}

export function defaultTableProps(designType: string): Record<string, unknown> {
  return buildDefaultProps(designTypes.value[designType]?.table || commonTableProps.value);
}

export function getDesignTypeLabel(type: string): string {
  return designTypes.value[type]?.label || type || $t('dev.texts.unknown');
}

export function guessDesignType(dbType: string, columnName = ''): string {
  const normalized = dbType.toLowerCase();
  if (columnName === 'id' || normalized.includes('serial')) return 'number';
  if (normalized.includes('bool')) return 'switch';
  if (normalized.includes('numeric') || normalized.includes('int')) return 'number';
  if (normalized.includes('timestamp')) return 'datetime';
  if (normalized === 'date') return 'date';
  if (normalized.includes('json')) return 'selects';
  if (normalized.includes('text')) return 'textarea';
  return 'string';
}

export function guessQueryType(dbType: string): string {
  const normalized = dbType.toLowerCase();
  if (normalized.includes('timestamp') || normalized === 'date') return 'between';
  if (normalized.includes('int') || normalized.includes('bool') || normalized.includes('numeric'))
    return 'eq';
  return 'like';
}

export function snakeToPascal(value: string): string {
  return value
    .split('_')
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join('');
}

export function snakeToCamel(value: string): string {
  const pascal = snakeToPascal(value);
  return pascal.charAt(0).toLowerCase() + pascal.slice(1);
}

function buildDefaultProps(configs: PropConfig[]): Record<string, unknown> {
  const result: Record<string, unknown> = {};
  for (const item of configs) {
    if (item.defaultValue !== undefined) {
      result[item.key] = item.defaultValue;
    }
  }
  return result;
}
