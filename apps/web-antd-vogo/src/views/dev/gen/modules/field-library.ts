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
  type: "bool" | "input" | "number" | "options" | "select" | "switch";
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
}

export const renderOptions: PropOption[] = [
  { label: "标签", value: "tag" },
  { label: "徽标", value: "badge" },
  { label: "图片", value: "image" },
  { label: "开关", value: "switch" },
  { label: "日期时间", value: "datetime" },
];

export const operatorOptions: PropOption[] = [
  { label: "等于", value: "eq" },
  { label: "包含", value: "like" },
  { label: "范围", value: "between" },
  { label: "大于", value: "gt" },
  { label: "小于", value: "lt" },
];

export const commonTableProps: PropConfig[] = [
  { key: "width", label: "列宽", placeholder: "例如 160", type: "number" },
  {
    key: "fixed",
    label: "固定列",
    options: [
      { label: "左侧", value: "left" },
      { label: "右侧", value: "right" },
    ],
    type: "select",
  },
  { key: "render", label: "渲染方式", options: renderOptions, type: "select" },
];

export const commonFormProps: PropConfig[] = [
  { key: "placeholder", label: "占位提示", placeholder: "请输入占位提示", type: "input" },
  {
    key: "span",
    label: "栅格宽度",
    options: [
      { label: "1列", value: 1 },
      { label: "2列", value: 2 },
      { label: "3列", value: 3 },
      { label: "4列", value: 4 },
    ],
    type: "select",
  },
  { key: "disabled", label: "禁用", type: "switch" },
];

export const designTypes: Record<string, DesignTypeConfig> = {
  pk: {
    color: "red",
    defaultDbType: "bigserial",
    defaultGoType: "int64",
    defaultTsType: "number",
    form: commonFormProps,
    icon: "lucide:key-round",
    label: "主键",
    table: commonTableProps,
  },
  string: {
    color: "blue",
    defaultDbType: "varchar(255)",
    defaultGoType: "string",
    defaultTsType: "string",
    form: commonFormProps,
    icon: "lucide:text-cursor-input",
    label: "单行文本",
    table: commonTableProps,
  },
  number: {
    color: "cyan",
    defaultDbType: "integer",
    defaultGoType: "int",
    defaultTsType: "number",
    form: [
      ...commonFormProps,
      { key: "min", label: "最小值", type: "number" },
      { key: "max", label: "最大值", type: "number" },
      { key: "precision", label: "小数位", type: "number" },
    ],
    icon: "lucide:hash",
    label: "数字",
    table: commonTableProps,
  },
  textarea: {
    color: "geekblue",
    defaultDbType: "text",
    defaultGoType: "string",
    defaultTsType: "string",
    form: [...commonFormProps, { key: "rows", label: "行数", defaultValue: 4, type: "number" }],
    icon: "lucide:file-text",
    label: "多行文本",
    table: commonTableProps,
  },
  select: {
    color: "purple",
    defaultDbType: "integer",
    defaultGoType: "int",
    defaultTsType: "number",
    form: [
      ...commonFormProps,
      { key: "dict-options", label: "选项配置", placeholder: "启用:1\n禁用:0", type: "options" },
    ],
    icon: "lucide:list-filter",
    label: "下拉单选",
    table: commonTableProps,
  },
  selects: {
    color: "purple",
    defaultDbType: "jsonb",
    defaultGoType: "string",
    defaultTsType: "string[]",
    form: [
      ...commonFormProps,
      { key: "dict-options", label: "选项配置", placeholder: "选项A:a\n选项B:b", type: "options" },
    ],
    icon: "lucide:list-checks",
    label: "下拉多选",
    table: commonTableProps,
  },
  radio: {
    color: "orange",
    defaultDbType: "integer",
    defaultGoType: "int",
    defaultTsType: "number",
    form: [
      ...commonFormProps,
      { key: "dict-options", label: "选项配置", placeholder: "男:1\n女:2", type: "options" },
    ],
    icon: "lucide:circle-dot",
    label: "单选框",
    table: commonTableProps,
  },
  checkbox: {
    color: "orange",
    defaultDbType: "jsonb",
    defaultGoType: "string",
    defaultTsType: "string[]",
    form: [
      ...commonFormProps,
      { key: "dict-options", label: "选项配置", placeholder: "选项A:a\n选项B:b", type: "options" },
    ],
    icon: "lucide:square-check",
    label: "复选框",
    table: commonTableProps,
  },
  switch: {
    color: "green",
    defaultDbType: "boolean",
    defaultGoType: "bool",
    defaultTsType: "boolean",
    form: [
      ...commonFormProps,
      { key: "checked-value", label: "开启值", defaultValue: true, type: "input" },
      { key: "unchecked-value", label: "关闭值", defaultValue: false, type: "input" },
    ],
    icon: "lucide:toggle-left",
    label: "开关",
    table: commonTableProps,
  },
  date: {
    color: "volcano",
    defaultDbType: "date",
    defaultGoType: "gtime.Time",
    defaultTsType: "string",
    form: commonFormProps,
    icon: "lucide:calendar-days",
    label: "日期",
    table: commonTableProps,
  },
  datetime: {
    color: "volcano",
    defaultDbType: "timestamp",
    defaultGoType: "gtime.Time",
    defaultTsType: "string",
    form: commonFormProps,
    icon: "lucide:calendar-clock",
    label: "日期时间",
    table: commonTableProps,
  },
  image: {
    color: "magenta",
    defaultDbType: "varchar(512)",
    defaultGoType: "string",
    defaultTsType: "string",
    form: [
      ...commonFormProps,
      { key: "limit", label: "上传数量", defaultValue: 1, type: "number" },
    ],
    icon: "lucide:image",
    label: "单图上传",
    table: commonTableProps,
  },
  images: {
    color: "magenta",
    defaultDbType: "jsonb",
    defaultGoType: "string",
    defaultTsType: "string[]",
    form: [
      ...commonFormProps,
      { key: "limit", label: "上传数量", defaultValue: 5, type: "number" },
    ],
    icon: "lucide:images",
    label: "多图上传",
    table: commonTableProps,
  },
  file: {
    color: "gold",
    defaultDbType: "varchar(512)",
    defaultGoType: "string",
    defaultTsType: "string",
    form: [
      ...commonFormProps,
      { key: "accept", label: "文件类型", placeholder: ".pdf,.docx", type: "input" },
    ],
    icon: "lucide:paperclip",
    label: "单文件",
    table: commonTableProps,
  },
  files: {
    color: "gold",
    defaultDbType: "jsonb",
    defaultGoType: "string",
    defaultTsType: "string[]",
    form: [
      ...commonFormProps,
      { key: "limit", label: "上传数量", defaultValue: 5, type: "number" },
      { key: "accept", label: "文件类型", placeholder: ".pdf,.docx", type: "input" },
    ],
    icon: "lucide:files",
    label: "多文件",
    table: commonTableProps,
  },
  editor: {
    color: "red",
    defaultDbType: "text",
    defaultGoType: "string",
    defaultTsType: "string",
    form: commonFormProps,
    icon: "lucide:panel-top",
    label: "富文本",
    table: commonTableProps,
  },
  icon: {
    color: "lime",
    defaultDbType: "varchar(128)",
    defaultGoType: "string",
    defaultTsType: "string",
    form: commonFormProps,
    icon: "lucide:icons",
    label: "图标选择",
    table: commonTableProps,
  },
  color: {
    color: "pink",
    defaultDbType: "varchar(32)",
    defaultGoType: "string",
    defaultTsType: "string",
    form: commonFormProps,
    icon: "lucide:palette",
    label: "颜色选择",
    table: commonTableProps,
  },
  remoteSelect: {
    color: "processing",
    defaultDbType: "bigint",
    defaultGoType: "int64",
    defaultTsType: "number",
    form: [
      ...commonFormProps,
      { key: "remote-table", label: "关联表", placeholder: "请选择关联表", type: "select" },
      { key: "remote-label", label: "显示字段", placeholder: "如 name", type: "input" },
      { key: "remote-value", label: "值字段", placeholder: "如 id", type: "input" },
    ],
    icon: "lucide:database",
    label: "远程单选",
    table: commonTableProps,
  },
  remoteSelects: {
    color: "processing",
    defaultDbType: "jsonb",
    defaultGoType: "string",
    defaultTsType: "number[]",
    form: [
      ...commonFormProps,
      { key: "remote-table", label: "关联表", placeholder: "请选择关联表", type: "select" },
      { key: "remote-label", label: "显示字段", placeholder: "如 name", type: "input" },
      { key: "remote-value", label: "值字段", placeholder: "如 id", type: "input" },
    ],
    icon: "lucide:database-zap",
    label: "远程多选",
    table: commonTableProps,
  },
};

export const commonFields: FieldPreset[] = [
  createPreset("id", "主键", "pk", "bigserial", {
    isEdit: 0,
    isList: 1,
    isPk: 1,
    isQuery: 0,
    isRequired: 0,
  }),
  createPreset("name", "名称", "string", "varchar(128)", { isRequired: 1, queryType: "like" }),
  createPreset("title", "标题", "string", "varchar(255)", { isRequired: 1, queryType: "like" }),
  createPreset("status", "状态", "select", "integer", {
    queryType: "eq",
    _formProps: { "dict-options": "启用:1\n禁用:0" },
  }),
  createPreset("sort", "排序", "number", "integer", { isQuery: 0 }),
  createPreset("remark", "备注", "textarea", "varchar(512)", { isList: 0, isQuery: 0 }),
];

export const baseFields: FieldPreset[] = [
  createPreset("tenant_id", "租户ID", "string", "varchar(32)", {
    isEdit: 0,
    isList: 0,
    isQuery: 1,
    isRequired: 1,
    queryType: "eq",
  }),
  createPreset("parent_id", "父级ID", "remoteSelect", "bigint", { isList: 0, queryType: "eq" }),
  createPreset("description", "描述", "textarea", "text", { isList: 0, isQuery: 0 }),
  createPreset("cover", "封面", "image", "varchar(512)", { isQuery: 0 }),
  createPreset("content", "内容", "editor", "text", { isList: 0, isQuery: 0 }),
  createPreset("price", "价格", "number", "numeric(12,2)", { queryType: "between" }),
];

export const seniorFields: FieldPreset[] = [
  createPreset("created_at", "创建时间", "datetime", "timestamp", {
    isEdit: 0,
    queryType: "between",
    _tableProps: { width: 180 },
  }),
  createPreset("updated_at", "更新时间", "datetime", "timestamp", {
    isEdit: 0,
    isList: 0,
    isQuery: 0,
  }),
  createPreset("deleted_at", "删除时间", "datetime", "timestamp", {
    isEdit: 0,
    isList: 0,
    isQuery: 0,
  }),
  createPreset("created_by", "创建人", "remoteSelect", "bigint", { isEdit: 0, queryType: "eq" }),
  createPreset("updated_by", "更新人", "remoteSelect", "bigint", {
    isEdit: 0,
    isList: 0,
    isQuery: 0,
  }),
  createPreset("deleted_by", "删除人", "remoteSelect", "bigint", {
    isEdit: 0,
    isList: 0,
    isQuery: 0,
  }),
];

export function createPreset(
  name: string,
  comment: string,
  designType: string,
  dbType: string,
  overrides: Partial<FieldPreset> = {},
): FieldPreset {
  const config = designTypes[designType] || designTypes.string;
  return {
    comment,
    dbType,
    designType,
    goType: config?.defaultGoType || "string",
    isEdit: overrides.isEdit ?? 1,
    isList: overrides.isList ?? 1,
    isPk: overrides.isPk ?? 0,
    isQuery: overrides.isQuery ?? 1,
    isRequired: overrides.isRequired ?? 0,
    name,
    queryType: overrides.queryType || guessQueryType(dbType),
    tsType: config?.defaultTsType || "string",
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
    defaultValue: preset.isPk ? undefined : "",
    name,
    nullable: preset.isRequired !== 1,
    _formProps: { ...preset._formProps },
    _tableProps: { ...preset._tableProps },
  };
}

export function defaultFormProps(designType: string): Record<string, unknown> {
  return buildDefaultProps(designTypes[designType]?.form || commonFormProps);
}

export function defaultTableProps(designType: string): Record<string, unknown> {
  return buildDefaultProps(designTypes[designType]?.table || commonTableProps);
}

export function getDesignTypeLabel(type: string): string {
  return designTypes[type]?.label || type || "未知";
}

export function guessDesignType(dbType: string, columnName = ""): string {
  const normalized = dbType.toLowerCase();
  if (columnName === "id" || normalized.includes("serial")) return "number";
  if (normalized.includes("bool")) return "switch";
  if (normalized.includes("numeric") || normalized.includes("int")) return "number";
  if (normalized.includes("timestamp")) return "datetime";
  if (normalized === "date") return "date";
  if (normalized.includes("json")) return "selects";
  if (normalized.includes("text")) return "textarea";
  return "string";
}

export function guessQueryType(dbType: string): string {
  const normalized = dbType.toLowerCase();
  if (normalized.includes("timestamp") || normalized === "date") return "between";
  if (normalized.includes("int") || normalized.includes("bool") || normalized.includes("numeric"))
    return "eq";
  return "like";
}

export function snakeToPascal(value: string): string {
  return value
    .split("_")
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join("");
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
