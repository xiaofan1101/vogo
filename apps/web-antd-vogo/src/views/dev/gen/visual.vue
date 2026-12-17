<script lang="ts" setup>
import type { TreeSelectProps } from 'ant-design-vue';

import type { DesignTypeConfig, VisualField } from './modules/field-library';

import type { GenApi } from '#/api/dev/gen';
import type { MenuApi } from '#/api/system/menu';

import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { IconPicker } from '@vben/common-ui';
import { IconifyIcon } from '@vben/icons';

import { message } from 'ant-design-vue';

import {
  editGenCodesApi,
  executeGenCodeApi,
  getGenColumnListApi,
  getGenSelectsApi,
  getGenTableListApi,
  previewGenCodeApi,
} from '#/api/dev/gen';
import { getMenuListApi } from '#/api/system/menu';
import BusinessDataView from '#/components/business-data-view.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';

import CreateTableDesigner from './modules/create-table-designer.vue';
import FieldConfigTable from './modules/field-config-table.vue';
import {
  defaultFormProps,
  defaultTableProps,
  designTypes,
  guessDesignType,
  guessQueryType,
  snakeToCamel,
  snakeToPascal,
} from './modules/field-library';
import HistoryList from './modules/history-list.vue';
import PreviewPanel from './modules/preview-panel.vue';

defineOptions({ name: 'VisualCodeGenerator' });

type SourceMode = 'create' | 'existing' | 'history';

const router = useRouter();

const sourceOptions = computed(
  () =>
    [
      {
        color: 'primary',
        desc: $t('dev.texts.selectADatabaseTableAndImportItsFieldsAutomatically'),
        icon: 'lucide:database',
        title: $t('dev.texts.selectAnExistingTable2'),
        value: 'existing',
      },
      {
        color: 'success',
        desc: $t('dev.texts.visuallyDesignAndCreateATable'),
        icon: 'lucide:circle-plus',
        title: $t('dev.texts.createANewTable'),
        value: 'create',
      },
      {
        color: 'warning',
        desc: $t('dev.texts.viewAndContinueConfiguringPreviousGenerationRecords'),
        icon: 'lucide:history',
        title: $t('dev.texts.history'),
        value: 'history',
      },
    ] as const,
);

const stepItems = computed(() => [
  { description: $t('dev.texts.selectOrCreateADatabaseTable'), title: $t('dev.texts.dataSource') },
  { description: $t('dev.texts.generationTypeAndMenu'), title: $t('dev.texts.basicConfiguration') },
  {
    description: $t('dev.texts.fieldPropertiesAndComponents'),
    title: $t('dev.texts.fieldConfiguration'),
  },
  {
    description: $t('dev.texts.previewCodeAndGenerate'),
    title: $t('dev.texts.previewAndGenerate'),
  },
]);

const autoOpsOptions = computed(() => [
  { label: $t('dev.texts.runGfGenDaoBeforeGeneration'), value: 'runDao' },
  { label: $t('dev.texts.forceOverwrite'), value: 'forcedCover' },
]);

const gridColsOptions = computed(() => [
  { label: $t('dev.texts.oneColumnPerRow'), value: 1 },
  { label: $t('dev.texts.twoColumnsPerRow'), value: 2 },
  { label: $t('dev.texts.threeColumnsPerRow'), value: 3 },
  { label: $t('dev.texts.fourColumnsPerRow'), value: 4 },
]);

const currentStep = ref(0);
const sourceMode = ref<SourceMode>('existing');
const loading = ref(false);
const previewLoading = ref(false);
const executeLoading = ref(false);
const tableOptions = ref<GenApi.TableItem[]>([]);
const menuTree = ref<TreeSelectProps['treeData']>([]);
const previewFiles = ref<GenApi.PreviewFile[]>([]);
const fields = ref<VisualField[]>([]);

const selects = ref<GenApi.SelectsData>({
  dictTypes: [],
  formModes: [],
  formRoles: [],
  genTypes: [],
  queryWheres: [],
  refTables: [],
  tableAligns: [],
});

const sourceForm = reactive({
  tableName: '',
});

const formData = reactive({
  businessName: '',
  genType: 10,
  id: undefined as string | undefined,
  moduleName: '',
  schemaName: 'shared',
  tableComment: '',
  tableName: '',
  varName: '',
});

const options = reactive({
  autoOps: ['runDao'] as string[],
  menu: {
    icon: 'lucide:file-list',
    name: '',
    pid: undefined as string | undefined,
    sort: 100,
  },
  presetStep: {
    formGridCols: 2,
  },
  tree: {
    pidColumn: 'parent_id',
    styleType: 1,
    titleColumn: 'name',
  },
});

const tableSelectOptions = computed(() =>
  tableOptions.value.map((item) => ({
    label: `${item.tableName} (${item.tableComment || $t('dev.texts.noTableDescription')})`,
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
    if (!['remoteSelect', 'remoteSelects'].includes(field.designType)) return false;
    return (
      !field._formProps?.['remote-table'] ||
      !field._formProps?.['remote-label'] ||
      !field._formProps?.['remote-value']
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

function buildMenuTreeData(list: MenuApi.Item[]): TreeSelectProps['treeData'] {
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
  await importTable(tableName, 'shared', table?.tableComment || '');
}

async function handleTableCreated(tableName: string) {
  await importTable(tableName, 'shared', '');
  sourceMode.value = 'existing';
  sourceForm.tableName = tableName;
  tableOptions.value = await getGenTableListApi();
  currentStep.value = 1;
}

async function importTable(tableName: string, schemaName: string, tableComment: string) {
  formData.id = undefined;
  formData.schemaName = schemaName || 'shared';
  formData.tableName = tableName;
  formData.tableComment = tableComment;
  fillNameFromTable(tableName, tableComment);
  const columns = await getGenColumnListApi(tableName, formData.schemaName);
  fields.value = columns.map((column) => tableColumnToField(column));
}

function handleHistorySelect(detail: GenApi.CodesDetail) {
  formData.id = detail.id;
  formData.genType = detail.genType;
  formData.tableName = detail.tableName;
  formData.tableComment = detail.tableComment;
  formData.moduleName = detail.moduleName;
  formData.businessName = detail.businessName;
  formData.schemaName = detail.schemaName || 'shared';
  formData.varName = detail.varName;
  sourceForm.tableName = detail.tableName;

  options.autoOps = [...detail.options.autoOps];
  options.menu.icon = detail.options.menu.icon;
  options.menu.name = detail.options.menu.name;
  options.menu.pid = detail.options.menu.pid;
  options.menu.sort = detail.options.menu.sort;
  options.presetStep.formGridCols = detail.options.presetStep.formGridCols;
  options.tree.styleType = detail.options.tree.styleType;
  options.tree.titleColumn = detail.options.tree.titleColumn;

  fields.value = detail.masterColumns.map((column) => masterColumnToField(column));
  currentStep.value = 1;
}

function fillNameFromTable(tableName: string, tableComment = '') {
  const pureName = tableName.replace(/^(sys|cms|member|admin|gen)_/, '');
  formData.moduleName = inferModuleName(tableName);
  formData.businessName = tableComment || pureName || tableName;
  formData.varName = snakeToPascal(tableName);
  options.menu.name = tableComment || pureName || tableName;
}

function inferModuleName(tableName: string) {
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

function tableColumnToField(column: GenApi.ColumnItem): VisualField {
  const designType = guessDesignType(column.sqlType, column.name);
  const config = (designTypes.value[designType] || designTypes.value.string) as DesignTypeConfig;
  return {
    comment: column.comment || column.name,
    dbType: column.sqlType,
    defaultValue: '',
    designType,
    goType: column.goType || config.defaultGoType,
    index: column.index,
    isEdit: column.isPrimary || column.name === 'tenant_id' ? 0 : 1,
    isList: column.name === 'deleted_at' || column.name === 'updated_at' ? 0 : 1,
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
  const config = (designTypes.value[designType] || designTypes.value.string) as DesignTypeConfig;
  return {
    comment: column.dc || column.name,
    dbType: column.sqlType,
    defaultValue: column.defaultValue ? String(column.defaultValue) : '',
    designType,
    goType: column.goType || config.defaultGoType,
    index: column.index,
    isEdit: column.isEdit ? 1 : 0,
    isList: column.isList ? 1 : 0,
    isPk: column.name === 'id' || column.index === 'PRI' ? 1 : 0,
    isQuery: column.isQuery ? 1 : 0,
    isRequired: column.required ? 1 : 0,
    length: column.length,
    name: column.name,
    nullable: column.isAllowNull === 'YES',
    queryType: queryWhereToQueryType(column.queryWhere),
    refTable: column.refTable,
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
    align: String(tableProps.align || 'left'),
    dataType: field.dbType.split('(')[0] || field.dbType,
    dc: field.comment || field.name,
    defaultValue: field.defaultValue || null,
    dictType: 0,
    extra: field.extra || '',
    formGridSpan: Number(field._formProps?.span || 1),
    formMode: designTypeToFormMode(field.designType),
    formRole: 'none',
    goName,
    goType: field.goType,
    id: index + 1,
    index: field.isPk ? 'PRI' : field.index || '',
    isAllowNull: field.nullable === false || field.isRequired ? 'NO' : 'YES',
    isEdit: field.isEdit === 1,
    isExport: field.isList === 1,
    isList: field.isList === 1,
    isQuery: field.isQuery === 1,
    isSort: false,
    length: columnLength > 0 ? columnLength : parseSqlLength(field.dbType),
    name: field.name,
    queryWhere: queryTypeToQueryWhere(field.queryType),
    refTable: field.refTable ?? '',
    required: field.isRequired === 1,
    sqlType: field.dbType,
    tsName: snakeToCamel(field.name),
    tsType: field.tsType,
    unique: false,
    // 0 交给生成器按字段类型设置列宽，避免覆盖主键、订单号等字段的默认值。
    width: Number(tableProps.width || 0),
  };
}

function formModeToDesignType(formMode: string, dbType: string, columnName: string) {
  const map: Record<string, string> = {
    Checkbox: 'checkbox',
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

function designTypeToFormMode(designType: string) {
  const map: Record<string, string> = {
    checkbox: 'Checkbox',
    color: 'Input',
    date: 'Time',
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

function queryTypeToQueryWhere(type: string) {
  const map: Record<string, string> = {
    between: 'BETWEEN',
    eq: '=',
    gt: '>',
    like: 'LIKE %...%',
    lt: '<',
  };
  return map[type] || '=';
}

function queryWhereToQueryType(type: string) {
  if (!type) return 'eq';
  if (type.includes('LIKE')) return 'like';
  if (type.includes('BETWEEN')) return 'between';
  if (type === '>') return 'gt';
  if (type === '<') return 'lt';
  return 'eq';
}

function parseSqlLength(sqlType: string) {
  const match = sqlType.match(/\((\d+)/);
  return match?.[1] ? Number(match[1]) : 0;
}

function validateSourceStep() {
  if (sourceMode.value === 'existing' && !formData.tableName) {
    message.warning($t('dev.texts.selectAnExistingTable'));
    return false;
  }
  if (sourceMode.value === 'create' && !formData.tableName) {
    message.warning($t('dev.texts.createAndImportANewTableFirst'));
    return false;
  }
  if (sourceMode.value === 'history' && !formData.id) {
    message.warning($t('dev.texts.selectAHistoryRecord'));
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
    message.warning($t('dev.texts.completeTheBasicConfiguration'));
    return false;
  }
  return true;
}

function validateFields() {
  if (fields.value.length === 0) {
    message.warning($t('dev.texts.configureAtLeastOneField'));
    return false;
  }
  const names = new Set<string>();
  for (const field of fields.value) {
    if (!field.name || !field.dbType) {
      message.warning($t('dev.texts.fieldNameAndDatabaseTypeAreRequired'));
      return false;
    }
    if (names.has(field.name)) {
      message.warning($t('dev.texts.fieldArg0IsDuplicated', { arg0: field.name }));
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
    columnOps: [],
    headOps: [],
    menu: {
      icon: options.menu.icon,
      name: options.menu.name || formData.businessName,
      pid: options.menu.pid ?? '0',
      sort: options.menu.sort,
    },
    presetStep: {
      formGridCols: options.presetStep.formGridCols,
    },
    tree: {
      styleType: options.tree.styleType,
      titleColumn: options.tree.titleColumn,
    },
  };
}

async function saveConfig() {
  if (!validateSourceStep() || !validateBasicStep() || !validateFields()) return '';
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
      generatorMode: 'xygo-visual',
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
    message.success($t('dev.texts.codeGeneratedSuccessfully'));
  } finally {
    executeLoading.value = false;
  }
}

onMounted(() => {
  loadInitialData();
});
useFieldAccess('dev:gen');
</script>

<template>
  <BusinessDataView fill :title="$t('navigation.VisualCodeGenerator')">
    <a-skeleton v-if="loading" active />
    <div v-else class="visual-shell">
      <a-steps
        class="visual-steps"
        :current="currentStep"
        :items="stepItems"
        label-placement="vertical"
      />

      <div class="visual-body">
        <section
          v-show="currentStep === 0"
          class="visual-step-content visual-step-content--compact"
        >
          <a-alert
            class="visual-warning"
            closable
            :message="
              $t(
                'dev.texts.restartTheBackendServiceAfterGenerationForTheChangesToTakeEffectIfRunGfG',
              )
            "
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
            :placeholder="$t('dev.texts.searchAndSelectADatabaseTable')"
            show-search
            @change="handleExistingTableChange"
          />

          <a-card
            v-else-if="sourceMode === 'create'"
            class="visual-step-panel"
            size="small"
            :title="$t('dev.texts.createANewTable')"
          >
            <CreateTableDesigner @created="handleTableCreated" />
          </a-card>

          <a-card v-else class="visual-step-panel" size="small" :title="$t('dev.texts.history')">
            <HistoryList @select="handleHistorySelect" />
          </a-card>
        </section>

        <section v-show="currentStep === 1" class="visual-step-content">
          <a-form :label-col="{ flex: '90px' }" label-align="left" layout="horizontal">
            <section>
              <h2 class="mb-3 text-base font-semibold">
                {{ $t('dev.texts.basicConfiguration') }}
              </h2>
              <div class="grid grid-cols-1 gap-x-6 md:grid-cols-2 xl:grid-cols-4">
                <a-form-item :label="$t('dev.texts.generationType')" required data-field="genType">
                  <a-select v-model:value="formData.genType" :options="selects.genTypes" />
                </a-form-item>
                <a-form-item :label="$t('dev.texts.entityName')" required data-field="varName">
                  <a-input
                    v-model:value="formData.varName"
                    :placeholder="$t('dev.texts.forExampleCmsarticle')"
                  />
                </a-form-item>
                <a-form-item :label="$t('dev.texts.database')">
                  <a-input value="default" disabled />
                </a-form-item>
                <a-form-item :label="$t('dev.texts.databaseTable2')" data-field="tableName">
                  <a-input v-model:value="formData.tableName" disabled />
                </a-form-item>
                <a-form-item label="Schema" data-field="schemaName">
                  <a-input v-model:value="formData.schemaName" disabled />
                </a-form-item>
                <a-form-item :label="$t('dev.texts.tableDescription')" data-field="tableComment">
                  <a-input
                    v-model:value="formData.tableComment"
                    :placeholder="$t('dev.texts.forExampleArticle')"
                  />
                </a-form-item>
                <a-form-item :label="$t('dev.texts.moduleName')" required data-field="moduleName">
                  <a-input
                    v-model:value="formData.moduleName"
                    :placeholder="$t('dev.texts.forExampleCms')"
                  />
                </a-form-item>
                <a-form-item
                  :label="$t('dev.texts.businessName')"
                  required
                  data-field="businessName"
                >
                  <a-input
                    v-model:value="formData.businessName"
                    :placeholder="$t('dev.texts.forExampleArticle')"
                  />
                </a-form-item>
              </div>
            </section>

            <section class="mt-6">
              <h2 class="mb-3 text-base font-semibold">{{ $t('dev.texts.advancedSettings') }}</h2>
              <a-checkbox-group v-model:value="options.autoOps" :options="autoOpsOptions" />
            </section>

            <section class="mt-6">
              <h2 class="mb-3 text-base font-semibold">
                {{ $t('dev.texts.menuConfiguration') }}
              </h2>
              <div class="grid grid-cols-1 gap-x-6 md:grid-cols-2 xl:grid-cols-4">
                <a-form-item :label="$t('dev.texts.parentMenu')">
                  <a-tree-select
                    v-model:value="options.menu.pid"
                    :tree-data="menuTree"
                    allow-clear
                    :placeholder="$t('dev.texts.selectAParentMenu')"
                    show-search
                    tree-node-filter-prop="title"
                  />
                </a-form-item>
                <a-form-item :label="$t('dev.texts.menuName')">
                  <a-input
                    v-model:value="options.menu.name"
                    :placeholder="$t('dev.texts.defaultsToTheBusinessName')"
                  />
                </a-form-item>
                <a-form-item :label="$t('dev.texts.menuIcon')">
                  <IconPicker v-model="options.menu.icon" :page-size="48" prefix="lucide" />
                </a-form-item>
                <a-form-item :label="$t('dev.texts.menuOrder')">
                  <a-input-number v-model:value="options.menu.sort" class="w-full" :min="0" />
                </a-form-item>
              </div>
            </section>

            <section class="mt-6">
              <h2 class="mb-3 text-base font-semibold">{{ $t('dev.texts.pageSettings') }}</h2>
              <div class="grid grid-cols-1 gap-x-6 md:grid-cols-2 xl:grid-cols-4">
                <a-form-item :label="$t('dev.texts.formGrid')">
                  <a-select
                    v-model:value="options.presetStep.formGridCols"
                    :options="gridColsOptions"
                  />
                </a-form-item>
                <a-form-item :label="$t('dev.texts.treeTitleField')">
                  <a-select
                    v-model:value="options.tree.titleColumn"
                    :options="fieldNameOptions"
                    allow-clear
                    show-search
                  />
                </a-form-item>
                <a-form-item :label="$t('dev.texts.treeParentField')">
                  <a-select
                    v-model:value="options.tree.pidColumn"
                    :options="fieldNameOptions"
                    allow-clear
                    show-search
                  />
                </a-form-item>
              </div>
            </section>
          </a-form>
        </section>

        <section v-show="currentStep === 2" class="visual-step-content visual-step-content--wide">
          <a-alert
            v-if="hasRemoteFieldsWithoutConfig"
            class="mb-4"
            :message="
              $t(
                'dev.texts.someRemoteSelectionFieldsDoNotHaveARelatedTableDisplayFieldOrValueFieldC',
              )
            "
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
          <a-button @click="router.push('/dev/gen')">{{ $t('dev.texts.backToList') }}</a-button>
          <a-button :disabled="currentStep === 0" @click="currentStep -= 1">
            {{ $t('dev.texts.previous') }}
          </a-button>
        </a-space>
        <a-space>
          <a-button v-if="currentStep < 2" type="primary" @click="handleNext">
            {{ $t('dev.texts.next') }}
          </a-button>
          <a-button
            v-if="currentStep === 2"
            :loading="previewLoading"
            type="primary"
            @click="handlePreview"
          >
            {{ $t('dev.texts.previewCode') }}
          </a-button>
          <a-button
            v-if="currentStep === 3"
            :loading="executeLoading"
            type="primary"
            @click="handleExecute"
          >
            {{ $t('dev.texts.generateCode') }}
          </a-button>
        </a-space>
      </div>
    </div>
  </BusinessDataView>
</template>

<style scoped>
/* The page frame fills the content height; the step body takes the remaining space so the footer stays at the bottom. */
.visual-shell {
  display: flex;
  flex: 1;
  flex-direction: column;
}

.visual-steps {
  padding: 0 12% 16px;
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
  padding-top: 24px;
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
  text-align: start;
}

.visual-step-panel {
  max-width: 1120px;
  margin: 0 auto;
  text-align: start;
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
  padding-top: 16px;
  margin-top: 24px;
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

.source-card__icon[data-color='primary'] {
  background: #1677ff;
}

.source-card__icon[data-color='success'] {
  background: #52c41a;
}

.source-card__icon[data-color='warning'] {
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
    padding-inline: 0;
  }

  .source-grid {
    grid-template-columns: 1fr;
  }
}
</style>
