<script lang="ts" setup>
import type { TreeSelectProps } from 'ant-design-vue';

import type { VisualField } from './modules/field-library';

import type { GenApi } from '#/api/dev/gen';

import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { IconPicker } from '@vben/common-ui';
import { IconifyIcon } from '@vben/icons';

import { message } from 'ant-design-vue';

import {
  createGenCodesApi,
  executeGenCodeApi,
  getGenColumnListApi,
  getGenDetailApi,
  getGenSelectsApi,
  getGenTableListApi,
  previewGenCodeApi,
  updateGenCodesApi,
} from '#/api/dev/gen';
import { getMenuListApi } from '#/api/system/menu';
import BusinessDataView from '#/components/business-data-view.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';

import {
  configurationError,
  fitGrid,
  treeFields,
  updateTree,
  validModuleName,
} from './modules/column-rules';
import CreateTableDesigner from './modules/create-table-designer.vue';
import FieldConfigTable from './modules/field-config-table.vue';
import { snakeToPascal } from './modules/field-library';
import {
  buildMenuTreeData,
  fieldsToMasterColumns,
  findFirstMenuId,
  inferModuleName,
  masterColumnToField,
  syncTableFields,
  tableColumnToField,
} from './modules/field-mapping';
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
const sourceLoading = ref(false);
const tableDesigner = ref<InstanceType<typeof CreateTableDesigner>>();
const creatingTable = computed(() => tableDesigner.value?.loading ?? false);
const historyList = ref<InstanceType<typeof HistoryList>>();
let sourceRequest = 0;
const loading = ref(false);
const syncing = ref(false);
const previewLoading = ref(false);
const executeLoading = ref(false);
const working = computed(() => syncing.value || previewLoading.value || executeLoading.value);
const tableOptions = ref<GenApi.TableItem[]>([]);
const menuTree = ref<TreeSelectProps['treeData']>([]);
const previewFiles = ref<GenApi.PreviewFile[]>([]);
const fields = ref<VisualField[]>([]);
const selectedIndex = ref(0);
// 记录本次导入/同步可配置的列，移出设计区不会删除数据库列。
const schemaFields = ref<VisualField[]>([]);
function setTableFields(next: VisualField[]) {
  selectedIndex.value = 0;
  fields.value = next;
  schemaFields.value = next;
}
let historyDetail: GenApi.CodesDetail | undefined;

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

let defaultMenuId: string | undefined;
function initialOptions() {
  return {
    autoOps: ['runDao'],
    menu: { icon: 'lucide:file-list', name: '', pid: defaultMenuId },
    presetStep: { formGridCols: 2 },
    tree: { pidColumn: '', titleColumn: '' },
  };
}
const options = reactive(initialOptions());

const tableSelectOptions = computed(() =>
  tableOptions.value.map((item) => ({
    label: `${item.tableName} (${item.tableComment || $t('dev.texts.noTableDescription')})`,
    value: item.tableName,
  })),
);

function setTree(genType: number, pid?: string) {
  updateTree(fields.value, options.tree, genType, formData.tableName, pid);
}
function setGrid(cols: number) {
  fitGrid(fields.value, cols);
}

async function loadInitialData() {
  loading.value = true;
  try {
    const [selectData, menus] = await Promise.all([
      getGenSelectsApi(),
      getMenuListApi(),
      refreshTables(),
    ]);
    selects.value = selectData;
    menuTree.value = buildMenuTreeData(menus);
    defaultMenuId = findFirstMenuId(menus);
  } finally {
    loading.value = false;
  }
}

function clearSource() {
  sourceRequest++;
  sourceLoading.value = false;
  sourceForm.tableName = '';
  historyDetail = undefined;
  formData.id = undefined;
  formData.tableName = '';
  formData.genType = Number(selects.value.genTypes[0]?.value ?? 10);
  // 强制覆盖和菜单位置只对选中的配置生效。
  Object.assign(options, initialOptions());
  setTableFields([]);
  previewFiles.value = [];
}

function changeSource(mode: SourceMode) {
  if (creatingTable.value || working.value || currentStep.value !== 0 || sourceMode.value === mode)
    return;
  clearSource();
  sourceMode.value = mode;
}

// 表和历史记录可以交替选择，甚至来自同一张表。只有最后一次选择能填表和推进步骤。
async function loadSource(value: string, createdComment?: string) {
  if (working.value || currentStep.value !== 0) return;
  clearSource();
  const request = sourceRequest;
  sourceLoading.value = true;
  try {
    if (sourceMode.value === 'history') {
      // 详情还未返回时也要能按 id 撤销已删除的选择。
      formData.id = value;
      const detail = await getGenDetailApi(value);
      if (request === sourceRequest) handleHistorySelect(detail);
      return;
    }

    const created = sourceMode.value === 'create';
    sourceMode.value = 'existing';
    sourceForm.tableName = value;
    const columns = await getGenColumnListApi(value, 'shared');
    if (request !== sourceRequest) return;
    const tableComment =
      createdComment ??
      tableOptions.value.find((item) => item.tableName === value)?.tableComment ??
      '';
    formData.schemaName = 'shared';
    formData.tableName = value;
    formData.tableComment = tableComment;
    fillNameFromTable(value, tableComment);
    setTableFields(columns.map((column) => tableColumnToField(column, formData.genType)));
    if (created) currentStep.value = 1;
  } catch {
    // 请求层已提示。清掉选中值，允许重新选同一张表重试。
    if (request === sourceRequest) clearSource();
  } finally {
    if (request === sourceRequest) sourceLoading.value = false;
  }
}

let tableRequest = 0;
async function refreshTables() {
  const request = ++tableRequest;
  try {
    const tables = await getGenTableListApi();
    if (request === tableRequest) tableOptions.value = tables;
  } catch {
    // 请求层已提示。刷新失败时仍保留可用列表，不能影响已经完成的建表或删除。
  }
}
function handleTableCreated(tableName: string, tableComment: string) {
  // 建表已完成。即使导入字段失败，候选列表也应包含刚建好的表。
  void refreshTables();
  void loadSource(tableName, tableComment);
}

async function syncColumns() {
  if (working.value || currentStep.value !== 2) return;
  if (!formData.tableName) {
    message.warning($t('dev.texts.selectADatabaseTableFirst'));
    return;
  }
  if (fields.value.length > 0 && !validateFields()) return;
  syncing.value = true;
  try {
    const columns = await getGenColumnListApi(formData.tableName, formData.schemaName);
    const next = syncTableFields(fields.value, columns, formData.genType);
    fitGrid(next, options.presetStep.formGridCols);
    updateTree(next, options.tree, formData.genType, formData.tableName);
    setTableFields(next);
    message.success($t('dev.texts.fieldsSynchronizedSuccessfully'));
  } finally {
    syncing.value = false;
  }
}

function handleHistoryDeleted(ids: string[]) {
  void refreshTables();
  if (sourceMode.value !== 'history' || !formData.id || !ids.includes(formData.id)) return;
  clearSource();
  currentStep.value = 0;
}

function handleHistorySelect(detail: GenApi.CodesDetail) {
  historyDetail = detail;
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
  options.presetStep.formGridCols = detail.options.presetStep.formGridCols;
  options.tree.pidColumn = detail.options.tree.pidColumn;
  options.tree.titleColumn = detail.options.tree.titleColumn;

  const order = new Map(detail.options.visualFields?.map((name, index) => [name, index]));
  const columns = detail.masterColumns.toSorted(
    (a, b) => (order.get(a.name) ?? Infinity) - (order.get(b.name) ?? Infinity),
  );
  setTableFields(columns.map((column) => masterColumnToField(column, detail.genType)));
  currentStep.value = 1;
}

function fillNameFromTable(tableName: string, tableComment = '') {
  const pureName = tableName.replace(/^(sys|cms|member|admin|gen)_/, '');
  formData.moduleName = inferModuleName(tableName);
  formData.businessName = tableComment || pureName || tableName;
  formData.varName = snakeToPascal(tableName);
  options.menu.name = tableComment || pureName || tableName;
}

function validateSourceStep() {
  if (sourceLoading.value) return false;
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
    !validModuleName(formData.moduleName) ||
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
    if (!field.name || !field.sqlType) {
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
  if (working.value || creatingTable.value) return;
  if (currentStep.value === 0 && !validateSourceStep()) return;
  if (currentStep.value === 1 && !validateBasicStep()) return;
  currentStep.value += 1;
}

function buildOptions(): GenApi.GenOptions {
  return {
    autoOps: options.autoOps,
    menu: {
      icon: options.menu.icon,
      name: options.menu.name || formData.businessName,
      pid: options.menu.pid ?? '0',
    },
    presetStep: { ...options.presetStep },
    tree: { ...options.tree },
    visualFields: fields.value.map((field) => field.name),
  };
}

async function saveConfig() {
  if (!validateSourceStep() || !validateBasicStep() || !validateFields()) return '';
  const config = buildOptions();
  const error = configurationError(
    fields.value,
    formData.genType,
    config,
    formData.tableName,
    selects.value,
  );
  if (error) {
    currentStep.value = error.column ? 2 : 1;
    if (error.column)
      selectedIndex.value = fields.value.findIndex(({ name }) => name === error.column);
    message.warning(error.message);
    return '';
  }
  const { id: recordId, ...writeFields } = {
    businessName: formData.businessName,
    dbName: historyDetail?.dbName,
    genTemplate: historyDetail?.genTemplate,
    genType: formData.genType,
    id: formData.id,
    masterColumns: JSON.stringify(fieldsToMasterColumns(fields.value)),
    moduleName: formData.moduleName,
    options: JSON.stringify(config),
    schemaName: formData.schemaName,
    tableComment: formData.tableComment,
    tableName: formData.tableName,
  };
  const result = recordId
    ? await updateGenCodesApi({ ...writeFields, id: recordId })
    : await createGenCodesApi(writeFields);
  // 预览前创建配置就已占用该表，即使后续预览失败也只能继续编辑已有配置。
  if (!formData.id) {
    tableRequest++;
    tableOptions.value = tableOptions.value.filter((item) => item.tableName !== formData.tableName);
  }
  formData.id = result.id;
  void historyList.value?.refresh();
  return result.id;
}

async function handlePreview() {
  if (working.value) return;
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
  if (working.value) return;
  executeLoading.value = true;
  try {
    const id = await saveConfig();
    if (!id) return;
    await executeGenCodeApi(id);
    void historyList.value?.refresh();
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
              :disabled="creatingTable"
              :class="{ 'source-card--active': sourceMode === item.value }"
              type="button"
              @click="changeSource(item.value)"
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
            :value="sourceForm.tableName"
            class="visual-main-select"
            :options="tableSelectOptions"
            :placeholder="$t('dev.texts.searchAndSelectADatabaseTable')"
            show-search
            @change="loadSource($event)"
          />

          <a-card
            v-else-if="sourceMode === 'create'"
            class="visual-step-panel"
            size="small"
            :title="$t('dev.texts.createANewTable')"
          >
            <CreateTableDesigner ref="tableDesigner" @created="handleTableCreated" />
          </a-card>

          <a-card v-else class="visual-step-panel" size="small" :title="$t('dev.texts.history')">
            <HistoryList ref="historyList" @select="loadSource" @deleted="handleHistoryDeleted" />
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
                  <a-select
                    v-model:value="formData.genType"
                    @change="setTree($event)"
                    :options="selects.genTypes"
                  />
                </a-form-item>
                <a-form-item :label="$t('dev.texts.entityName')" required data-field="varName">
                  <a-input
                    :value="formData.varName"
                    readonly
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
              <div class="grid grid-cols-1 gap-x-6 md:grid-cols-2 xl:grid-cols-3">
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
              </div>
            </section>

            <section class="mt-6">
              <h2 class="mb-3 text-base font-semibold">{{ $t('dev.texts.pageSettings') }}</h2>
              <div class="grid grid-cols-1 gap-x-6 md:grid-cols-2 xl:grid-cols-4">
                <a-form-item :label="$t('dev.texts.formGrid')">
                  <a-select
                    v-model:value="options.presetStep.formGridCols"
                    @change="setGrid"
                    :options="gridColsOptions"
                  />
                </a-form-item>
                <a-form-item
                  v-if="formData.genType === 11"
                  :label="$t('dev.texts.parentId')"
                  required
                >
                  <a-select
                    :value="options.tree.pidColumn || undefined"
                    :options="treeFields(fields, true)"
                    @update:value="setTree(formData.genType, $event)"
                  />
                </a-form-item>
                <a-form-item
                  v-if="formData.genType === 11"
                  :label="$t('dev.texts.treeTitleField')"
                  required
                >
                  <a-select
                    v-model:value="options.tree.titleColumn"
                    :options="treeFields(fields, false)"
                    allow-clear
                    show-search
                  />
                </a-form-item>
              </div>
            </section>
          </a-form>
        </section>

        <section
          v-show="currentStep === 2"
          class="visual-step-content visual-step-content--wide"
          :inert="working"
        >
          <FieldConfigTable
            :key="formData.tableName"
            v-model="fields"
            v-model:selected-index="selectedIndex"
            :selects="selects"
            :table-name="formData.tableName"
            :schema-fields="schemaFields"
            :syncing="syncing"
            :gen-type="formData.genType"
            :grid-cols="options.presetStep.formGridCols"
            @sync="syncColumns"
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
          <a-button :disabled="working || creatingTable" @click="router.push('/dev/gen')">{{
            $t('dev.texts.backToList')
          }}</a-button>
          <a-button :disabled="currentStep === 0 || working" @click="currentStep -= 1">
            {{ $t('dev.texts.previous') }}
          </a-button>
        </a-space>
        <a-space>
          <a-button
            v-if="currentStep < 2"
            :disabled="creatingTable"
            :loading="sourceLoading"
            type="primary"
            @click="handleNext"
          >
            {{ $t('dev.texts.next') }}
          </a-button>
          <a-button
            v-if="currentStep === 2"
            :disabled="syncing"
            :loading="previewLoading"
            type="primary"
            @click="handlePreview"
          >
            {{ $t('dev.texts.previewCode') }}
          </a-button>
          <a-button
            v-if="currentStep === 3"
            :disabled="previewLoading"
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

.source-card:disabled {
  cursor: not-allowed;
  opacity: 0.65;
}

.source-card:hover:not(:disabled),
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
