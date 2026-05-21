<script lang="ts" setup>
import type { TreeSelectProps } from "ant-design-vue";

import { computed, onMounted, reactive, ref } from "vue";
import { useRouter } from "vue-router";

import { IconPicker } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";

import { message } from "ant-design-vue";

import {
  editGenCodesApi,
  executeGenCodeApi,
  type GenApi,
  getGenColumnListApi,
  getGenSelectsApi,
  getGenTableListApi,
  previewGenCodeApi,
} from "#/api/dev/gen";
import { getMenuListApi, type MenuApi } from "#/api/system/menu";

import CreateTableDesigner from "./modules/create-table-designer.vue";
import FieldConfigTable from "./modules/field-config-table.vue";
import {
  defaultFormProps,
  defaultTableProps,
  designTypes,
  guessDesignType,
  guessQueryType,
  snakeToCamel,
  snakeToPascal,
  type VisualField,
} from "./modules/field-library";
import HistoryList from "./modules/history-list.vue";
import PreviewPanel from "./modules/preview-panel.vue";

defineOptions({ name: "VisualCodeGenerator" });

type SourceMode = "create" | "existing" | "history";

const router = useRouter();

const sourceOptions = [
  {
    color: "primary",
    desc: "从数据库中选择表自动导入字段",
    icon: "lucide:database",
    title: "选择已有表",
    value: "existing",
  },
  {
    color: "success",
    desc: "可视化设计表结构并创建",
    icon: "lucide:circle-plus",
    title: "从零建表",
    value: "create",
  },
  {
    color: "warning",
    desc: "查看并继续配置历史生成记录",
    icon: "lucide:history",
    title: "历史记录",
    value: "history",
  },
] as const;

const stepItems = [
  { description: "选择或创建数据表", title: "数据源" },
  { description: "生成类型与菜单", title: "基础配置" },
  { description: "字段属性与组件", title: "字段配置" },
  { description: "预览代码并生成", title: "预览生成" },
];

const headOpsOptions = [
  { label: "新增表单按钮", value: "add" },
  { label: "批量删除按钮", value: "batchDel" },
  { label: "导出按钮", value: "export" },
];

const columnOpsOptions = [
  { label: "编辑", value: "edit" },
  { label: "状态修改", value: "status" },
  { label: "删除", value: "del" },
  { label: "详情页", value: "detail" },
  { label: "开启勾选列", value: "check" },
  { label: "不过滤权限", value: "skipAuth" },
];

const autoOpsOptions = [
  { label: "生成菜单权限", value: "genMenuPermissions" },
  { label: "生成前运行 gf gen dao", value: "runDao" },
  { label: "生成后运行 gf gen service", value: "runService" },
  { label: "生成字典选项", value: "genFuncDict" },
  { label: "强制覆盖", value: "forcedCover" },
];

const gridColsOptions = [
  { label: "一行一列", value: 1 },
  { label: "一行两列", value: 2 },
  { label: "一行三列", value: 3 },
  { label: "一行四列", value: 4 },
];

const currentStep = ref(0);
const sourceMode = ref<SourceMode>("existing");
const loading = ref(false);
const previewLoading = ref(false);
const executeLoading = ref(false);
const showAdvanced = ref(false);
const tableOptions = ref<GenApi.TableItem[]>([]);
const menuTree = ref<TreeSelectProps["treeData"]>([]);
const previewFiles = ref<GenApi.PreviewFile[]>([]);
const fields = ref<VisualField[]>([]);

const selects = ref<GenApi.SelectsData>({
  dictTypes: [],
  formModes: [],
  formRoles: [],
  genTypes: [],
  queryWheres: [],
  tableAligns: [],
});

const sourceForm = reactive({
  tableName: "",
});

const formData = reactive({
  businessName: "",
  genType: 10,
  id: undefined as string | undefined,
  moduleName: "",
  schemaName: "shared",
  tableComment: "",
  tableName: "",
  varName: "",
});

const options = reactive({
  autoOps: ["genMenuPermissions", "runDao"] as string[],
  columnOps: ["edit", "del", "view", "status", "check"] as string[],
  genPaths: {
    api: "",
    controller: "",
    service: "",
    view: "",
  },
  headOps: ["add", "batchDel", "export"] as string[],
  menu: {
    icon: "lucide:file-list",
    name: "",
    pid: undefined as string | undefined,
    sort: 100,
  },
  presetStep: {
    formGridCols: 2,
  },
  tree: {
    pidColumn: "parent_id",
    titleColumn: "name",
  },
});

const tableSelectOptions = computed(() =>
  tableOptions.value.map((item) => ({
    label: `${item.tableName} (${item.tableComment || "未设置表说明"})`,
    value: item.tableName,
  })),
);

const fieldNameOptions = computed(() =>
  fields.value.map((field) => ({
    label: `${field.name} (${field.comment || field.name})`,
    value: field.name,
  })),
);

const hasRemoteFieldsWithoutConfig = computed(() =>
  fields.value.some((field) => {
    if (!["remoteSelect", "remoteSelects"].includes(field.designType)) return false;
    return (
      !field._formProps?.["remote-table"] ||
      !field._formProps?.["remote-label"] ||
      !field._formProps?.["remote-value"]
    );
  }),
);

async function loadInitialData() {
  loading.value = true;
  try {
    const [selectData, tables, menus] = await Promise.all([
      getGenSelectsApi(),
      getGenTableListApi(),
      getMenuListApi(),
    ]);
    selects.value = selectData;
    tableOptions.value = tables;
    menuTree.value = buildMenuTreeData(menus);
    formData.genType = Number(selectData.genTypes[0]?.value ?? 10);
    options.menu.pid = findFirstMenuId(menus);
  } finally {
    loading.value = false;
  }
}

function buildMenuTreeData(list: MenuApi.Item[]): TreeSelectProps["treeData"] {
  return list
    .filter((item) => item.type !== 2)
    .map((item) => ({
      children: item.children?.length ? buildMenuTreeData(item.children) : undefined,
      key: item.id,
      title: item.title || item.name,
      value: item.id,
    }));
}

function findFirstMenuId(list: MenuApi.Item[]): string | undefined {
  for (const item of list) {
    if (item.type !== 2) return item.id;
    const childId = item.children?.length ? findFirstMenuId(item.children) : undefined;
    if (childId) return childId;
  }
  return undefined;
}

async function handleExistingTableChange(tableName: string) {
  const table = tableOptions.value.find((item) => item.tableName === tableName);
  await importTable(tableName, "shared", table?.tableComment || "");
}

async function handleTableCreated(tableName: string, schemaName: string) {
  await importTable(tableName, schemaName, "");
  sourceMode.value = "existing";
  sourceForm.tableName = tableName;
  tableOptions.value = await getGenTableListApi();
  currentStep.value = 1;
}

async function importTable(tableName: string, schemaName: string, tableComment: string) {
  formData.id = undefined;
  formData.schemaName = schemaName || "shared";
  formData.tableName = tableName;
  formData.tableComment = tableComment;
  fillNameFromTable(tableName, tableComment);
  const columns = await getGenColumnListApi(tableName, formData.schemaName);
  fields.value = columns.map((column) => tableColumnToField(column));
}

function handleHistorySelect(detail: GenApi.CodesDetail) {
  const normalizedOptions = normalizeOptions(detail.options);
  formData.id = detail.id;
  formData.genType = detail.genType;
  formData.tableName = detail.tableName;
  formData.tableComment = detail.tableComment;
  formData.moduleName = detail.moduleName;
  formData.businessName = detail.businessName;
  formData.schemaName = detail.schemaName || "shared";
  formData.varName = detail.varName;
  sourceForm.tableName = detail.tableName;

  options.headOps = normalizedOptions.headOps || options.headOps;
  options.columnOps = normalizedOptions.columnOps || options.columnOps;
  options.autoOps = normalizedOptions.autoOps || options.autoOps;
  options.menu.icon = normalizedOptions.menu?.icon || options.menu.icon;
  options.menu.name = normalizedOptions.menu?.name || detail.businessName;
  options.menu.pid = normalizedOptions.menu?.pid || options.menu.pid;
  options.menu.sort = normalizedOptions.menu?.sort || options.menu.sort;
  options.presetStep.formGridCols =
    normalizedOptions.presetStep?.formGridCols || options.presetStep.formGridCols;
  options.tree.titleColumn = normalizedOptions.tree?.titleColumn || options.tree.titleColumn;

  fields.value = normalizeJsonArray<GenApi.MasterColumn>(detail.masterColumns).map((column) =>
    masterColumnToField(column),
  );
  currentStep.value = 1;
}

function fillNameFromTable(tableName: string, tableComment = "") {
  const pureName = tableName.replace(/^(sys|cms|member|admin|gen)_/, "");
  formData.moduleName = inferModuleName(tableName);
  formData.businessName = tableComment || pureName || tableName;
  formData.varName = snakeToPascal(tableName);
  options.menu.name = tableComment || pureName || tableName;
}

function inferModuleName(tableName: string) {
  const prefix = tableName.split("_")[0] || "";
  const prefixMap: Record<string, string> = {
    admin: "system",
    cms: "cms",
    gen: "dev",
    member: "member",
    sys: "system",
  };
  return prefixMap[prefix] || prefix || "system";
}

function tableColumnToField(column: GenApi.ColumnItem): VisualField {
  const designType = guessDesignType(column.sqlType, column.name);
  const config = (designTypes[designType] || designTypes.string) as NonNullable<
    (typeof designTypes)[string]
  >;
  return {
    comment: column.comment || column.name,
    dbType: column.sqlType,
    defaultValue: "",
    designType,
    goType: column.goType || config.defaultGoType,
    index: column.index,
    isEdit: column.isPrimary || column.name === "tenant_id" ? 0 : 1,
    isList: column.name === "deleted_at" || column.name === "updated_at" ? 0 : 1,
    isPk: column.isPrimary ? 1 : 0,
    isQuery: column.isPrimary ? 0 : 1,
    isRequired: column.isNullable ? 0 : 1,
    length: column.length,
    name: column.name,
    nullable: column.isNullable,
    queryType: guessQueryType(column.sqlType),
    tsType: column.tsType || config.defaultTsType,
    _formProps: defaultFormProps(designType),
    _tableProps: defaultTableProps(designType),
  };
}

function masterColumnToField(column: GenApi.MasterColumn): VisualField {
  const designType = formModeToDesignType(column.formMode, column.sqlType, column.name);
  const config = (designTypes[designType] || designTypes.string) as NonNullable<
    (typeof designTypes)[string]
  >;
  return {
    comment: column.dc || column.name,
    dbType: column.sqlType,
    defaultValue: column.defaultValue ? String(column.defaultValue) : "",
    designType,
    goType: column.goType || config.defaultGoType,
    index: column.index,
    isEdit: column.isEdit ? 1 : 0,
    isList: column.isList ? 1 : 0,
    isPk: column.name === "id" || column.index === "PRI" ? 1 : 0,
    isQuery: column.isQuery ? 1 : 0,
    isRequired: column.required ? 1 : 0,
    length: column.length,
    name: column.name,
    nullable: column.isAllowNull === "YES",
    queryType: queryWhereToQueryType(column.queryWhere),
    tsType: column.tsType || config.defaultTsType,
    _formProps: defaultFormProps(designType),
    _tableProps: { ...defaultTableProps(designType), width: column.width || undefined },
  };
}

function fieldToMasterColumn(field: VisualField, index: number): GenApi.MasterColumn {
  const goName = snakeToPascal(field.name);
  const tableProps = field._tableProps || {};
  const columnLength = field.length ?? 0;
  return {
    align: String(tableProps.align || "left"),
    dataType: field.dbType.split("(")[0] || field.dbType,
    dc: field.comment || field.name,
    defaultValue: field.defaultValue || null,
    dictType: 0,
    extra: field.extra || "",
    formGridSpan: Number(field._formProps?.span || 1),
    formMode: designTypeToFormMode(field.designType),
    formRole: "none",
    goName,
    goType: field.goType,
    id: index + 1,
    index: field.isPk ? "PRI" : field.index || "",
    isAllowNull: field.nullable === false || field.isRequired ? "NO" : "YES",
    isEdit: field.isEdit === 1,
    isExport: field.isList === 1,
    isList: field.isList === 1,
    isQuery: field.isQuery === 1,
    isSort: false,
    length: columnLength > 0 ? columnLength : parseSqlLength(field.dbType),
    name: field.name,
    queryWhere: queryTypeToQueryWhere(field.queryType),
    required: field.isRequired === 1,
    sqlType: field.dbType,
    tsName: snakeToCamel(field.name),
    tsType: field.tsType,
    unique: false,
    width: Number(tableProps.width || 150),
  };
}

function formModeToDesignType(formMode: string, dbType: string, columnName: string) {
  const map: Record<string, string> = {
    Checkbox: "checkbox",
    Input: "string",
    InputEditor: "editor",
    InputNumber: "number",
    InputTextarea: "textarea",
    Radio: "radio",
    Select: "select",
    SelectMultiple: "selects",
    Switch: "switch",
    Time: dbType === "date" ? "date" : "datetime",
    UploadFile: "file",
    UploadFiles: "files",
    UploadImage: "image",
    UploadImages: "images",
  };
  return map[formMode] || guessDesignType(dbType, columnName);
}

function designTypeToFormMode(designType: string) {
  const map: Record<string, string> = {
    checkbox: "Checkbox",
    color: "Input",
    date: "Time",
    datetime: "Time",
    editor: "InputEditor",
    file: "UploadFile",
    files: "UploadFiles",
    icon: "Input",
    image: "UploadImage",
    images: "UploadImages",
    number: "InputNumber",
    radio: "Radio",
    remoteSelect: "Select",
    remoteSelects: "SelectMultiple",
    select: "Select",
    selects: "SelectMultiple",
    string: "Input",
    switch: "Switch",
    textarea: "InputTextarea",
  };
  return map[designType] || "Input";
}

function queryTypeToQueryWhere(type: string) {
  const map: Record<string, string> = {
    between: "BETWEEN",
    eq: "=",
    gt: ">",
    like: "LIKE %...%",
    lt: "<",
  };
  return map[type] || "=";
}

function queryWhereToQueryType(type: string) {
  if (!type) return "eq";
  if (type.includes("LIKE")) return "like";
  if (type.includes("BETWEEN")) return "between";
  if (type === ">") return "gt";
  if (type === "<") return "lt";
  return "eq";
}

function parseSqlLength(sqlType: string) {
  const match = sqlType.match(/\((\d+)/);
  return match?.[1] ? Number(match[1]) : 0;
}

function validateSourceStep() {
  if (sourceMode.value === "existing" && !formData.tableName) {
    message.warning("请选择已有表");
    return false;
  }
  if (sourceMode.value === "create" && !formData.tableName) {
    message.warning("请先创建并导入新表");
    return false;
  }
  if (sourceMode.value === "history" && !formData.id) {
    message.warning("请选择历史记录");
    return false;
  }
  return true;
}

function validateBasicStep() {
  if (
    !formData.genType ||
    !formData.tableName ||
    !formData.moduleName ||
    !formData.businessName ||
    !formData.varName
  ) {
    message.warning("请补齐基础配置");
    return false;
  }
  return true;
}

function validateFields() {
  if (fields.value.length === 0) {
    message.warning("请至少配置一个字段");
    return false;
  }
  const names = new Set<string>();
  for (const field of fields.value) {
    if (!field.name || !field.dbType) {
      message.warning("字段名和数据库类型不能为空");
      return false;
    }
    if (names.has(field.name)) {
      message.warning(`字段 ${field.name} 重复`);
      return false;
    }
    names.add(field.name);
  }
  return true;
}

function handleNext() {
  if (currentStep.value === 0 && !validateSourceStep()) return;
  if (currentStep.value === 1 && !validateBasicStep()) return;
  currentStep.value += 1;
}

function buildOptions(): GenApi.GenOptions {
  return {
    autoOps: options.autoOps,
    columnOps: options.columnOps,
    headOps: options.headOps,
    menu: {
      icon: options.menu.icon,
      name: options.menu.name || formData.businessName,
      pid: options.menu.pid,
      sort: options.menu.sort,
    },
    presetStep: {
      formGridCols: options.presetStep.formGridCols,
    },
    tree: {
      titleColumn: options.tree.titleColumn,
    },
  };
}

async function saveConfig() {
  if (!validateSourceStep() || !validateBasicStep() || !validateFields()) return "";
  const result = await editGenCodesApi({
    businessName: formData.businessName,
    genType: formData.genType,
    id: formData.id,
    masterColumns: JSON.stringify(
      fields.value.map((field, index) => fieldToMasterColumn(field, index)),
    ),
    moduleName: formData.moduleName,
    options: JSON.stringify({
      ...buildOptions(),
      generatorMode: "xygo-visual",
      genPaths: options.genPaths,
      visualFields: fields.value,
    }),
    schemaName: formData.schemaName,
    tableComment: formData.tableComment,
    tableName: formData.tableName,
    varName: formData.varName,
  });
  formData.id = result.id;
  return result.id;
}

async function handlePreview() {
  previewLoading.value = true;
  try {
    const id = await saveConfig();
    if (!id) return;
    const result = await previewGenCodeApi(id);
    previewFiles.value = result.files || [];
    currentStep.value = 3;
  } finally {
    previewLoading.value = false;
  }
}

async function handleExecute() {
  executeLoading.value = true;
  try {
    const id = await saveConfig();
    if (!id) return;
    await executeGenCodeApi(id);
    message.success("代码生成成功");
  } finally {
    executeLoading.value = false;
  }
}

function normalizeOptions(value: unknown): GenApi.GenOptions {
  if (typeof value === "string" && value) {
    try {
      return JSON.parse(value) as GenApi.GenOptions;
    } catch {
      return {};
    }
  }
  if (value && typeof value === "object") return value as GenApi.GenOptions;
  return {};
}

function normalizeJsonArray<T>(value: unknown): T[] {
  if (Array.isArray(value)) return value as T[];
  if (typeof value === "string" && value) {
    try {
      const parsed = JSON.parse(value);
      return Array.isArray(parsed) ? (parsed as T[]) : [];
    } catch {
      return [];
    }
  }
  return [];
}

onMounted(() => {
  loadInitialData();
});
</script>

<template>
  <div class="visual-page">
    <a-card class="visual-shell" :body-style="{ padding: 0 }" :loading="loading">
      <div class="visual-steps">
        <a-steps :current="currentStep" :items="stepItems" label-placement="vertical" />
      </div>

      <div class="visual-body">
        <section
          v-show="currentStep === 0"
          class="visual-step-content visual-step-content--compact"
        >
          <a-alert
            class="visual-warning"
            closable
            message="生成后需重启后端服务才能生效。若勾选了「生成前运行 gf gen dao」，请确保 hack/config.yaml 与 manifest/config/config.yaml 的数据库连接配置一致。"
            show-icon
            type="warning"
          />

          <div class="source-grid">
            <button
              v-for="item in sourceOptions"
              :key="item.value"
              class="source-card"
              :class="{ 'source-card--active': sourceMode === item.value }"
              type="button"
              @click="sourceMode = item.value"
            >
              <span class="source-card__icon" :data-color="item.color">
                <IconifyIcon :icon="item.icon" />
              </span>
              <span class="source-card__body">
                <span class="source-card__title">{{ item.title }}</span>
                <span class="source-card__desc">{{ item.desc }}</span>
              </span>
            </button>
          </div>

          <a-select
            v-if="sourceMode === 'existing'"
            v-model:value="sourceForm.tableName"
            class="visual-main-select"
            :options="tableSelectOptions"
            placeholder="搜索并选择数据库表..."
            show-search
            @change="handleExistingTableChange"
          />

          <a-card
            v-else-if="sourceMode === 'create'"
            class="visual-step-panel"
            size="small"
            title="从零建表"
          >
            <CreateTableDesigner @created="handleTableCreated" />
          </a-card>

          <a-card v-else class="visual-step-panel" size="small" title="历史记录">
            <HistoryList @select="handleHistorySelect" />
          </a-card>
        </section>

        <section v-show="currentStep === 1" class="visual-step-content">
          <a-form :label-col="{ flex: '90px' }" label-align="left" layout="horizontal">
            <a-divider orientation="left">基础配置</a-divider>
            <div class="grid grid-cols-1 gap-x-6 md:grid-cols-2 xl:grid-cols-4">
              <a-form-item label="生成类型" required>
                <a-select v-model:value="formData.genType" :options="selects.genTypes" />
              </a-form-item>
              <a-form-item label="实体命名" required>
                <a-input v-model:value="formData.varName" placeholder="如 CmsArticle" />
              </a-form-item>
              <a-form-item label="数据库">
                <a-input value="default" disabled />
              </a-form-item>
              <a-form-item label="数据库表">
                <a-input v-model:value="formData.tableName" disabled />
              </a-form-item>
              <a-form-item label="Schema">
                <a-input v-model:value="formData.schemaName" disabled />
              </a-form-item>
              <a-form-item label="表说明">
                <a-input v-model:value="formData.tableComment" placeholder="如 文章" />
              </a-form-item>
              <a-form-item label="模块名称" required>
                <a-input v-model:value="formData.moduleName" placeholder="如 cms" />
              </a-form-item>
              <a-form-item label="业务名称" required>
                <a-input v-model:value="formData.businessName" placeholder="如 文章" />
              </a-form-item>
            </div>

            <a-divider orientation="left">表格头部按钮组</a-divider>
            <a-checkbox-group v-model:value="options.headOps" :options="headOpsOptions" />

            <a-divider orientation="left">表格列操作</a-divider>
            <a-checkbox-group v-model:value="options.columnOps" :options="columnOpsOptions" />

            <a-divider orientation="left">高级设置</a-divider>
            <a-checkbox-group v-model:value="options.autoOps" :options="autoOpsOptions" />

            <a-divider orientation="left">菜单配置</a-divider>
            <div class="grid grid-cols-1 gap-x-6 md:grid-cols-2 xl:grid-cols-4">
              <a-form-item label="上级菜单">
                <a-tree-select
                  v-model:value="options.menu.pid"
                  :tree-data="menuTree"
                  allow-clear
                  placeholder="请选择上级菜单"
                  show-search
                  tree-node-filter-prop="title"
                />
              </a-form-item>
              <a-form-item label="菜单名称">
                <a-input v-model:value="options.menu.name" placeholder="默认使用业务名称" />
              </a-form-item>
              <a-form-item label="菜单图标">
                <IconPicker v-model="options.menu.icon" :page-size="48" prefix="lucide" />
              </a-form-item>
              <a-form-item label="菜单排序">
                <a-input-number v-model:value="options.menu.sort" class="w-full" :min="0" />
              </a-form-item>
            </div>

            <a-divider orientation="left">页面设置</a-divider>
            <div class="grid grid-cols-1 gap-x-6 md:grid-cols-2 xl:grid-cols-4">
              <a-form-item label="表单栅格">
                <a-select
                  v-model:value="options.presetStep.formGridCols"
                  :options="gridColsOptions"
                />
              </a-form-item>
              <a-form-item label="树名称字段">
                <a-select
                  v-model:value="options.tree.titleColumn"
                  :options="fieldNameOptions"
                  allow-clear
                  show-search
                />
              </a-form-item>
              <a-form-item label="树父级字段">
                <a-select
                  v-model:value="options.tree.pidColumn"
                  :options="fieldNameOptions"
                  allow-clear
                  show-search
                />
              </a-form-item>
            </div>

            <a-button size="small" type="link" @click="showAdvanced = !showAdvanced">
              {{ showAdvanced ? "收起路径配置" : "展开路径配置" }}
            </a-button>
            <div v-show="showAdvanced" class="mt-3 grid grid-cols-1 gap-x-6 md:grid-cols-2">
              <a-form-item label="API路径">
                <a-input v-model:value="options.genPaths.api" placeholder="默认使用后端模板路径" />
              </a-form-item>
              <a-form-item label="Controller路径">
                <a-input
                  v-model:value="options.genPaths.controller"
                  placeholder="默认使用后端模板路径"
                />
              </a-form-item>
              <a-form-item label="Service路径">
                <a-input
                  v-model:value="options.genPaths.service"
                  placeholder="默认使用后端模板路径"
                />
              </a-form-item>
              <a-form-item label="前端路径">
                <a-input v-model:value="options.genPaths.view" placeholder="默认使用前端模板路径" />
              </a-form-item>
            </div>
          </a-form>
        </section>

        <section v-show="currentStep === 2" class="visual-step-content visual-step-content--wide">
          <a-alert
            v-if="hasRemoteFieldsWithoutConfig"
            class="mb-4"
            message="存在远程选择字段未配置关联表、显示字段或值字段。"
            show-icon
            type="warning"
          />
          <FieldConfigTable
            v-model="fields"
            :schema-name="formData.schemaName"
            :selects="selects"
            :table-name="formData.tableName"
            :table-options="tableOptions"
          />
        </section>

        <section v-show="currentStep === 3" class="visual-step-content">
          <PreviewPanel
            :execute-loading="executeLoading"
            :files="previewFiles"
            :preview-loading="previewLoading"
            @execute="handleExecute"
            @preview="handlePreview"
          />
        </section>
      </div>

      <div class="visual-footer">
        <a-space>
          <a-button @click="router.push('/dev/gen')">返回列表</a-button>
          <a-button :disabled="currentStep === 0" @click="currentStep -= 1">上一步</a-button>
        </a-space>
        <a-space>
          <a-button v-if="currentStep < 2" type="primary" @click="handleNext">下一步</a-button>
          <a-button
            v-if="currentStep === 2"
            :loading="previewLoading"
            type="primary"
            @click="handlePreview"
          >
            预览代码
          </a-button>
          <a-button
            v-if="currentStep === 3"
            :loading="executeLoading"
            type="primary"
            @click="handleExecute"
          >
            执行生成
          </a-button>
        </a-space>
      </div>
    </a-card>
  </div>
</template>

<style scoped>
.visual-page {
  padding: 12px;
}

.visual-shell {
  min-height: calc(100vh - 108px);
}

.visual-shell :deep(.ant-card-body) {
  display: flex;
  flex-direction: column;
  min-height: calc(100vh - 108px);
}

.visual-steps {
  padding: 20px 12% 12px;
  border-bottom: 1px solid hsl(var(--border));
}

.visual-steps :deep(.ant-steps-item-title) {
  font-weight: 600;
}

.visual-steps :deep(.ant-steps-item-description) {
  font-size: 12px;
}

.visual-body {
  flex: 1;
  padding: 26px 32px;
}

.visual-step-content {
  max-width: 1280px;
  min-height: 520px;
  margin: 0 auto;
}

.visual-step-content--compact {
  max-width: 1120px;
  text-align: center;
}

.visual-step-content--wide {
  max-width: 1680px;
}

.visual-warning {
  max-width: 1120px;
  margin: 0 auto 18px;
  text-align: left;
}

.visual-step-panel {
  max-width: 1120px;
  margin: 0 auto;
  text-align: left;
}

.visual-main-select {
  width: 100%;
  max-width: 420px;
  margin-top: 22px;
}

.visual-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 58px;
  padding: 12px 22px;
  border-top: 1px solid hsl(var(--border));
}

.source-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 18px;
  width: 100%;
  max-width: 1120px;
  margin: 0 auto;
}

.source-card {
  display: grid;
  gap: 12px;
  place-items: center center;
  min-height: 140px;
  padding: 22px 18px;
  text-align: center;
  cursor: pointer;
  background: hsl(var(--background));
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  transition:
    border-color 0.2s ease,
    box-shadow 0.2s ease;
}

.source-card:hover,
.source-card--active {
  border-color: #1677ff;
  box-shadow: 0 0 0 2px rgb(22 119 255 / 12%);
}

.source-card__icon {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 52px;
  height: 52px;
  font-size: 22px;
  color: #fff;
  border-radius: 8px;
}

.source-card__icon[data-color="primary"] {
  background: #1677ff;
}

.source-card__icon[data-color="success"] {
  background: #52c41a;
}

.source-card__icon[data-color="warning"] {
  background: #faad14;
}

.source-card__body {
  display: grid;
  gap: 6px;
}

.source-card__title {
  font-size: 15px;
  font-weight: 600;
}

.source-card__desc {
  font-size: 12px;
  line-height: 1.5;
  color: #8c8c8c;
}

@media (max-width: 960px) {
  .visual-steps {
    padding-inline: 18px;
  }

  .visual-body {
    padding: 20px 16px;
  }

  .source-grid {
    grid-template-columns: 1fr;
  }
}
</style>
