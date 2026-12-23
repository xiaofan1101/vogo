<script lang="ts" setup>
import type { TreeSelectProps } from 'ant-design-vue';

import type { VisualField } from './modules/field-library';

import type { GenApi } from '#/api/dev/gen';

import { computed, onActivated, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { useAccess } from '@vben/access';
import { IconPicker } from '@vben/common-ui';
import { IconifyIcon } from '@vben/icons';
import { getTabKey, useTabbarStore } from '@vben/stores';

import { message, Modal } from 'ant-design-vue';

import {
  createGenCodesApi,
  executeGenCodeApi,
  getGenColumnListApi,
  getGenDetailApi,
  getGenSelectsApi,
  getGenTableListApi,
  previewGenCodeApi,
  syncGenColumnsApi,
  updateGenCodesApi,
} from '#/api/dev/gen';
import { getMenuListApi } from '#/api/system/menu';
import BusinessDataView from '#/components/business-data-view.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';

import {
  configurationError,
  fitGrid,
  restoreDraft,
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
import PreviewPanel from './modules/preview-panel.vue';

defineOptions({ name: 'GenConfig' });

type SourceMode = 'create' | 'existing';
type Action = 'execute' | 'preview' | 'reset' | 'save' | 'sync';

const { hasAccessByCodes } = useAccess();
const canEdit = computed(() => hasAccessByCodes(['dev:gen:edit']));
const canSync = computed(() => hasAccessByCodes(['dev:gen:sync']));
const route = useRoute();

const router = useRouter();
const tabbar = useTabbarStore();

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
let sourceRequest = 0;
const loading = ref(false);
const loadFailed = ref(false);
const action = ref<Action>();
const working = computed(() => !!action.value || loading.value || loadFailed.value);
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
let saved: GenApi.CodesDetail | undefined;
// 同步已写入数据库时，即使详情回读失败，重试也只重新读取，不能再提交旧字段。
let pendingSync: 'reset' | 'sync' | undefined;
// 缓存的编辑器再次用于新增时加一，原配置迟到的请求结果不能写进新的草稿。
let editorSession = 0;
let closedDuringCreate = false;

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
  id: '',
  dbName: 'default',
  genTemplate: 0,
  genStatus: 0,
  createdAt: '',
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

async function loadData() {
  const session = editorSession;
  loading.value = true;
  try {
    const id = formData.id || String(route.params.id);
    const [selectData, menus, detail] = await Promise.all([
      getGenSelectsApi(),
      getMenuListApi(),
      id === 'new' ? refreshTables() : getGenDetailApi(id),
    ]);
    if (session !== editorSession) return;
    selects.value = selectData;
    menuTree.value = buildMenuTreeData(menus);
    defaultMenuId = findFirstMenuId(menus);
    if (detail) {
      loadDetail(detail);
      if (!pendingSync) currentStep.value = 1;
      pendingSync = undefined;
    }
    loadFailed.value = false;
  } catch {
    if (session === editorSession) loadFailed.value = true;
  } finally {
    if (session === editorSession) loading.value = false;
  }
}

function clearSource() {
  sourceRequest++;
  sourceLoading.value = false;
  sourceForm.tableName = '';
  formData.tableName = '';
  formData.genType = Number(selects.value.genTypes[0]?.value ?? 10);
  // 切换表时不沿用上一张表的强制覆盖和菜单位置。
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

// 只接受最后一次选择的表，避免迟到的字段覆盖当前选择。
async function loadSource(value: string, createdComment?: string) {
  if (working.value || currentStep.value !== 0) return;
  clearSource();
  const request = sourceRequest;
  sourceLoading.value = true;
  try {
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
    // 请求层已提示。刷新失败时仍保留可用列表，不能影响已经完成的建表。
  }
}
function handleTableCreated(tableName: string, tableComment: string) {
  // 建表已完成。即使导入字段失败，候选列表也应包含刚建好的表。
  void refreshTables();
  void loadSource(tableName, tableComment);
}

function draft(): GenApi.CodesDetail {
  return {
    ...formData,
    options: buildOptions(),
    masterColumns: fieldsToMasterColumns(fields.value),
  };
}

function loadDetail(detail: GenApi.CodesDetail) {
  // 保存一份归一化后的服务端配置，后续同步只恢复用户在此基础上做的修改。
  const config = detail.options;
  const baseline = {
    ...detail,
    options: {
      ...config,
      menu: { ...config.menu, pid: config.menu.pid || defaultMenuId || '0' },
      visualFields: config.visualFields ?? detail.masterColumns.map(({ name }) => name),
    },
    masterColumns: fieldsToMasterColumns(
      detail.masterColumns.map((column) => masterColumnToField(column, detail.genType)),
    ),
  };
  const next = structuredClone(baseline);
  if (pendingSync && saved) {
    restoreDraft(saved, draft(), next, pendingSync === 'reset');
    fitGrid(next.masterColumns, next.options.presetStep.formGridCols);
    updateTree(next.masterColumns, next.options.tree, next.genType, next.tableName);
  }
  const { options: settings, masterColumns, ...info } = next;
  const order = new Map(settings.visualFields.map((name, index) => [name, index]));
  masterColumns.sort((a, b) => (order.get(a.name) ?? Infinity) - (order.get(b.name) ?? Infinity));
  Object.assign(formData, info);
  Object.assign(options, settings);
  setTableFields(masterColumns.map((column) => masterColumnToField(column, next.genType)));
  saved = baseline;
}

async function syncColumns(reset: boolean) {
  if (working.value || currentStep.value !== 2 || !formData.tableName) return;
  const session = editorSession;
  action.value = reset ? 'reset' : 'sync';
  try {
    if (formData.id) {
      await syncGenColumnsApi(formData.id, reset);
      if (session !== editorSession) return;
      pendingSync = reset ? 'reset' : 'sync';
      await loadData();
    } else {
      // 未保存的草稿没有记录 ID，只读取真实列，不提前创建配置。
      const columns = await getGenColumnListApi(formData.tableName, formData.schemaName);
      const next = syncTableFields(fields.value, columns, formData.genType);
      fitGrid(next, options.presetStep.formGridCols);
      updateTree(next, options.tree, formData.genType, formData.tableName);
      setTableFields(next);
    }
    if (session === editorSession && !loadFailed.value)
      message.success(
        reset ? $t('dev.texts.resetSuccessfully') : $t('dev.texts.fieldsSynchronizedSuccessfully'),
      );
  } finally {
    if (session === editorSession) action.value = undefined;
  }
}

function confirmReset() {
  Modal.confirm({
    title: $t('dev.texts.confirmReset'),
    content: $t('dev.texts.confirmResetFields'),
    onOk: () => syncColumns(true),
  });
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
    autoOps: [...options.autoOps],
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

// 重新新增会复用标签键，切回原标签又会更新标签对象。首次保存期间只追踪原标签是否曾被移除。
function watchCreatingTab(tabKey: string) {
  return watch(
    () => tabbar.getTabs.some((tab) => tab.key === tabKey),
    (open) => {
      if (!open) closedDuringCreate = true;
    },
    { flush: 'sync', once: true },
  );
}

async function saveConfig() {
  if (!validateBasicStep()) {
    currentStep.value = 1;
    return '';
  }
  if (!validateFields()) {
    currentStep.value = 2;
    return '';
  }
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
    dbName: formData.dbName,
    genTemplate: formData.genTemplate,
    genType: formData.genType,
    id: formData.id,
    masterColumns: JSON.stringify(fieldsToMasterColumns(fields.value)),
    moduleName: formData.moduleName,
    options: JSON.stringify(config),
    schemaName: formData.schemaName,
    tableComment: formData.tableComment,
    tableName: formData.tableName,
  };
  const session = editorSession;
  const tabKey = getTabKey(route);
  const stopWatching = recordId ? undefined : watchCreatingTab(tabKey);
  try {
    const result = recordId
      ? await updateGenCodesApi({ ...writeFields, id: recordId })
      : await createGenCodesApi(writeFields);
    if (session !== editorSession || closedDuringCreate) return '';
    formData.id = result.id;
    saved = draft();
    if (!recordId) await openSavedLocation(tabKey, result.id);
    return result.id;
  } finally {
    stopWatching?.();
  }
}

// 首次保存后标签改用已保存的地址，仍沿用新增页的标签键，保留当前步骤和进行中的预览。
async function openSavedLocation(tabKey: string, id: string) {
  const location = { path: `/dev/gen/config/${id}`, query: { pageKey: tabKey } };
  if (getTabKey(route) === tabKey) {
    await router.replace(location);
    return;
  }
  // 保存期间已切到别的页面，只改这个标签的地址：切回时打开已保存的配置，不会当成新的新增页清空。
  const { fullPath } = router.resolve(location);
  tabbar.$patch((state) => {
    const index = state.tabs.findIndex((tab) => tab.key === tabKey);
    const tab = state.tabs[index];
    if (tab) state.tabs.splice(index, 1, { ...tab, ...location, fullPath, params: { id } });
  });
}

async function submit(operation: 'execute' | 'preview' | 'save') {
  if (working.value || !canEdit.value || currentStep.value === 0) return;
  const session = editorSession;
  action.value = operation;
  try {
    const id = await saveConfig();
    if (!id) return;
    if (operation === 'preview') {
      const result = await previewGenCodeApi(id);
      if (session !== editorSession) return;
      previewFiles.value = result.files;
      currentStep.value = 3;
    } else if (operation === 'execute') {
      const result = await executeGenCodeApi(id);
      // 代码已写入项目，标签被重新用于新增时也要告知结果。
      Modal.success({
        title: $t('dev.texts.generatedSuccessfully'),
        content: $t('dev.texts.generatedArg0Files', { arg0: result.files.length }),
      });
    } else if (session === editorSession) {
      message.success($t('dev.texts.savedSuccessfully'));
    }
  } finally {
    if (session === editorSession) action.value = undefined;
  }
}

function confirmExecute() {
  Modal.confirm({
    title: $t('dev.texts.confirmGeneration'),
    content: $t('dev.texts.generateTheCodeNow'),
    onOk: () => submit('execute'),
  });
}

onMounted(loadData);
onActivated(() => {
  // 原标签可能在首次保存返回前就已关闭，复用缓存时也要清掉尚未拿到 ID 的草稿。
  if (route.params.id === 'new' && (formData.id || closedDuringCreate)) {
    editorSession++;
    closedDuringCreate = false;
    action.value = undefined;
    formData.id = '';
    saved = undefined;
    pendingSync = undefined;
    currentStep.value = 0;
    clearSource();
    void loadData();
  }
});
useFieldAccess('dev:gen');
</script>

<template>
  <BusinessDataView fill :title="$t('navigation.GenConfig')">
    <a-skeleton v-if="loading && !pendingSync" active />
    <a-space v-else-if="loadFailed">
      <a-button @click="router.push('/dev/gen')">{{ $t('dev.texts.backToList') }}</a-button>
      <a-button type="primary" @click="loadData">{{ $t('common.refresh') }}</a-button>
    </a-space>
    <div v-else class="visual-shell">
      <a-steps
        class="visual-steps"
        :current="formData.id ? currentStep - 1 : currentStep"
        :items="formData.id ? stepItems.slice(1) : stepItems"
        label-placement="vertical"
      />

      <div class="visual-body">
        <section
          v-if="!formData.id"
          v-show="currentStep === 0"
          class="visual-step-content visual-step-content--compact"
        >
          <div class="source-grid">
            <button
              v-for="item in sourceOptions"
              :key="item.value"
              class="source-card"
              :aria-pressed="sourceMode === item.value"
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
            :value="sourceForm.tableName || undefined"
            class="visual-main-select"
            :loading="sourceLoading"
            :options="tableSelectOptions"
            :placeholder="$t('dev.texts.searchAndSelectADatabaseTable')"
            option-filter-prop="label"
            show-search
            @change="loadSource($event)"
          />

          <a-card
            v-else
            class="visual-step-panel"
            size="small"
            :title="$t('dev.texts.createANewTable')"
          >
            <CreateTableDesigner ref="tableDesigner" @created="handleTableCreated" />
          </a-card>
        </section>

        <section v-show="currentStep === 1" class="visual-step-content" :inert="working">
          <a-alert
            class="mb-4"
            closable
            :message="
              $t(
                'dev.texts.restartTheBackendServiceAfterGenerationForTheChangesToTakeEffectIfRunGfG',
              )
            "
            show-icon
            type="warning"
          />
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
                <a-form-item :label="$t('dev.texts.database')" data-field="dbName">
                  <a-input :value="formData.dbName" disabled />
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
                    :value="options.menu.pid === '0' ? undefined : options.menu.pid"
                    :tree-data="menuTree"
                    allow-clear
                    :placeholder="$t('dev.texts.selectAParentMenu')"
                    show-search
                    tree-node-filter-prop="title"
                    @update:value="(pid: string | undefined) => (options.menu.pid = pid || '0')"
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
                    option-filter-prop="label"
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
            :gen-type="formData.genType"
            :grid-cols="options.presetStep.formGridCols"
          >
            <template #actions>
              <a-button
                v-if="formData.id && canSync"
                size="small"
                danger
                :loading="action === 'reset'"
                :disabled="working"
                @click="confirmReset"
              >
                {{ $t('dev.texts.resetFields') }}
              </a-button>
              <a-button
                v-if="!formData.id || canSync"
                size="small"
                :loading="action === 'sync'"
                :disabled="working"
                @click="syncColumns(false)"
              >
                {{ $t('dev.texts.synchronizeDatabaseFields') }}
              </a-button>
            </template>
          </FieldConfigTable>
        </section>

        <section v-show="currentStep === 3" class="visual-step-content">
          <PreviewPanel :files="previewFiles" />
        </section>
      </div>

      <div class="visual-footer">
        <a-space wrap>
          <a-button :disabled="working || creatingTable" @click="router.push('/dev/gen')">
            {{ $t('dev.texts.backToList') }}
          </a-button>
          <a-button
            :disabled="currentStep <= (formData.id ? 1 : 0) || working"
            @click="currentStep -= 1"
          >
            {{ $t('dev.texts.previous') }}
          </a-button>
        </a-space>
        <a-space wrap>
          <a-button
            v-if="currentStep > 0 && currentStep < 3 && canEdit"
            :disabled="working"
            :loading="action === 'save'"
            @click="submit('save')"
          >
            {{ $t('dev.texts.saveConfigurationOnly') }}
          </a-button>
          <a-button
            v-if="currentStep >= 2 && canEdit && hasAccessByCodes(['dev:gen:preview'])"
            :disabled="working"
            :loading="action === 'preview'"
            :type="currentStep === 2 ? 'primary' : 'default'"
            @click="submit('preview')"
          >
            {{ $t('dev.texts.previewCode') }}
          </a-button>
          <a-button
            v-if="currentStep >= 2 && canEdit && hasAccessByCodes(['dev:gen:execute'])"
            :disabled="working"
            :loading="action === 'execute'"
            :type="currentStep === 3 ? 'primary' : 'default'"
            @click="confirmExecute"
          >
            {{ $t('dev.texts.generateCode') }}
          </a-button>
          <a-button
            v-if="currentStep < 2 && (currentStep !== 0 || sourceMode === 'existing')"
            :disabled="working || creatingTable"
            :loading="sourceLoading"
            type="primary"
            @click="handleNext"
          >
            {{ $t('dev.texts.next') }}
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
  margin: 0 auto;
}

.visual-step-content--compact {
  max-width: 1120px;
  text-align: center;
}

.visual-step-content--wide {
  max-width: 1680px;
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
  position: sticky;
  bottom: 0;
  z-index: 2;
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
  padding: 12px 0;
  margin-top: 24px;
  background: hsl(var(--card));
  border-top: 1px solid hsl(var(--border));
}

.source-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 18px;
  width: 100%;
  max-width: 760px;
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
