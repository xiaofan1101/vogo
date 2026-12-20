<script lang="ts" setup>
import type { TreeSelectProps } from 'ant-design-vue';

import type { GenApi } from '#/api/dev/gen';
import type { MenuApi } from '#/api/system/menu';

import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { IconPicker } from '@vben/common-ui';

import { message, Modal } from 'ant-design-vue';

import {
  createGenCodesApi,
  executeGenCodeApi,
  getGenColumnListApi,
  getGenDetailApi,
  getGenSelectsApi,
  previewGenCodeApi,
  syncGenColumnsApi,
  updateGenCodesApi,
} from '#/api/dev/gen';
import { getMenuListApi } from '#/api/system/menu';
import BusinessDataView from '#/components/business-data-view.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';

import {
  changeControl,
  changeReference,
  configurationError,
  fitGrid,
  normalizeColumn,
  referenceTableOptions,
  restoreDraft,
  setEditable,
  showReference,
  treeFields,
  updateTree,
  validModuleName,
} from './modules/column-rules';
import ControlProperties from './modules/control-properties.vue';
import {
  controlOptions,
  controls,
  formRoleOptions,
  isManagedColumn,
  queryModes,
  queryOptions,
} from './modules/controls';
import { snakeToPascal } from './modules/field-library';
import { fieldsToMasterColumns, tableColumnToField } from './modules/field-mapping';

defineOptions({ name: 'GenConfig' });

const route = useRoute();
const router = useRouter();
const loading = ref(false);
const loadFailed = ref(false);
const locked = computed(() => loading.value || loadFailed.value || !formData.value.tableName);
const activeTab = ref('basic');
const menuTree = ref<TreeSelectProps['treeData']>([]);

// Form data
const formData = ref<GenApi.CodesDetail>({
  id: '',
  genType: 0,
  genTemplate: 0,
  varName: '',
  options: {
    tree: { titleColumn: '', pidColumn: '' },

    autoOps: [],
    menu: { pid: '0', icon: '', name: '' },
    presetStep: { formGridCols: 2 },
  },
  dbName: '',
  tableName: '',
  tableComment: '',
  moduleName: '',
  businessName: '',
  schemaName: '',
  masterColumns: [],
  genStatus: 0,
  createdAt: '',
});

// Select options
const selects = ref<GenApi.SelectsData>({
  genTypes: [],
  formModes: [],
  formRoles: [],
  queryWheres: [],
  tableAligns: [],
  dictTypes: [],
  refTables: [],
});

function setTree(genType: number, pid?: string) {
  const detail = formData.value;
  updateTree(detail.masterColumns, detail.options.tree, genType, detail.tableName, pid);
}
function setGrid(cols: number) {
  fitGrid(formData.value.masterColumns, cols);
}

// Code preview
const previewOpen = ref(false);
const previewFiles = ref<GenApi.PreviewFile[]>([]);
const previewActiveKey = ref('');

// Main-table column definitions
const masterColumns = computed(() => [
  { dataIndex: 'name', title: $t('dev.texts.fieldColumnName'), width: 180, fixed: 'left' as const },
  { dataIndex: 'dc', title: $t('dev.texts.fieldDescription'), width: 160 },
  { dataIndex: 'isEdit', title: $t('dev.texts.edit2'), width: 50 },
  { dataIndex: 'required', title: $t('dev.texts.required'), width: 80 },
  { dataIndex: 'unique', title: $t('dev.texts.unique'), width: 70 },
  { dataIndex: 'formMode', title: $t('dev.texts.formComponent'), width: 140 },
  { dataIndex: 'props', title: $t('dev.texts.formProperties'), width: 104 },
  { dataIndex: 'dictType', title: $t('dev.texts.bindDictionary'), width: 160 },
  { dataIndex: 'refTable', title: $t('dev.texts.referenceTable'), width: 180 },
  { dataIndex: 'formRole', title: $t('dev.texts.validationRule'), width: 120 },
  { dataIndex: 'formGridSpan', key: 'formGridSpan', width: 100 },
  { dataIndex: 'isList', title: $t('dev.texts.list'), width: 50 },
  { dataIndex: 'isExport', title: $t('dev.texts.export'), width: 70 },
  { dataIndex: 'isSort', title: $t('dev.texts.defaultOrder'), width: 130 },
  { dataIndex: 'isQuery', title: $t('dev.texts.search'), width: 70 },
  { dataIndex: 'queryWhere', title: $t('dev.texts.queryCondition'), width: 130 },
  { dataIndex: 'align', title: $t('dev.texts.alignment'), width: 90 },
  { dataIndex: 'width', title: $t('dev.texts.columnWidth'), width: 120 },
]);

// Advanced operation options
const autoOpsOptions = computed(() => [
  { label: $t('dev.texts.runGfGenDaoBeforeGeneration'), value: 'runDao' },
  { label: $t('dev.texts.forceOverwrite'), value: 'forcedCover' },
]);

// Form grid column options
const gridColsOptions = computed(() => [
  { value: 1, label: $t('dev.texts.oneColumnPerRow') },
  { value: 2, label: $t('dev.texts.twoColumnsPerRow') },
  { value: 3, label: $t('dev.texts.threeColumnsPerRow') },
  { value: 4, label: $t('dev.texts.fourColumnsPerRow') },
]);

// Field span options derived from the global form grid.
const formGridSpanOptions = computed(() => {
  const cols = formData.value.options.presetStep.formGridCols;
  const labels = [
    $t('dev.texts.spanOneColumn'),
    $t('dev.texts.spanTwoColumns'),
    $t('dev.texts.spanThreeColumns'),
    $t('dev.texts.spanFourColumns'),
  ];
  return Array.from({ length: cols }, (_, i) => ({
    value: i + 1,
    label: labels[i] || $t('dev.texts.spanArg0Columns', { arg0: i + 1 }),
  }));
});

/** Build the parent-menu selection tree. */
function buildMenuTreeData(list: MenuApi.Item[]): TreeSelectProps['treeData'] {
  return list.map((item) => ({
    children: item.children ? buildMenuTreeData(item.children) : [],
    title: item.title || item.name,
    value: item.id,
  }));
}

function findFirstMenuId(list: MenuApi.Item[]) {
  return list[0]?.id;
}

function handleParentMenuChange(value?: string) {
  formData.value.options.menu.pid = value ?? '0';
}

let saved: GenApi.CodesDetail | undefined;
// 回读失败时保留原草稿，刷新成功后仍按这次操作合并。
let pendingSync: 'reset' | 'sync' | undefined;

function snapshot(detail: GenApi.CodesDetail) {
  return JSON.parse(JSON.stringify(detail)) as GenApi.CodesDetail;
}

async function newDraft() {
  const tableName = String(route.query.tableName ?? '');
  const genType = Number(route.query.genType);
  const columns = await getGenColumnListApi(tableName, 'shared');
  const detail = snapshot(formData.value);
  detail.tableName = tableName;
  detail.schemaName = 'shared';
  detail.varName = snakeToPascal(tableName);
  detail.moduleName = String(route.query.moduleName ?? '');
  detail.businessName = String(route.query.businessName ?? '');
  detail.tableComment = String(route.query.tableComment ?? '');
  detail.options.menu.name = detail.businessName;
  detail.genType = genType;
  detail.masterColumns = fieldsToMasterColumns(
    columns.map((column) => tableColumnToField(column, genType)),
  );
  updateTree(detail.masterColumns, detail.options.tree, genType, tableName);
  return detail;
}

async function loadData() {
  const id = String(route.params.id);
  if (!id || id === 'undefined') return;
  loading.value = true;
  try {
    const [detail, selectsData, menus] = await Promise.all([
      id === 'new' ? newDraft() : getGenDetailApi(id),
      getGenSelectsApi(),
      getMenuListApi(),
    ]);
    loadFailed.value = false;
    detail.masterColumns.forEach((col) => normalizeColumn(col, detail.genType));
    selects.value = selectsData;
    menuTree.value = buildMenuTreeData(menus);
    const firstMenuId = findFirstMenuId(menus);
    if (!detail.options.menu.pid && firstMenuId !== undefined)
      detail.options.menu.pid = firstMenuId;
    const baseline = snapshot(detail);
    if (pendingSync && saved && detail.id === formData.value.id) {
      restoreDraft(saved, formData.value, detail, pendingSync === 'reset');
      fitGrid(detail.masterColumns, detail.options.presetStep.formGridCols);
      updateTree(detail.masterColumns, detail.options.tree, detail.genType, detail.tableName);
    }
    saved = baseline;
    pendingSync = undefined;
    formData.value = detail;
  } catch {
    // 同步或重置可能已写入，回读失败时不允许拿旧配置再次覆盖。
    loadFailed.value = true;
  } finally {
    loading.value = false;
  }
}

async function handleSave(action: 'generate' | 'preview' | 'save') {
  if (locked.value) return;
  const detail = formData.value;
  if (!validModuleName(detail.moduleName)) {
    activeTab.value = 'basic';
    message.warning($t('dev.texts.enterAModuleNameSuchAsSystem'));
    return;
  }
  const error = configurationError(
    detail.masterColumns,
    detail.genType,
    detail.options,
    detail.tableName,
    selects.value,
  );
  if (error) {
    activeTab.value = error.column ? 'columns' : 'basic';
    message.warning(error.message);
    return;
  }
  loading.value = true;
  try {
    const { id: recordId, ...writeFields } = {
      id: detail.id || undefined,
      genType: formData.value.genType,
      genTemplate: formData.value.genTemplate,
      dbName: formData.value.dbName,
      tableName: formData.value.tableName,
      tableComment: formData.value.tableComment,
      moduleName: formData.value.moduleName,
      businessName: formData.value.businessName,
      schemaName: formData.value.schemaName,
      options: JSON.stringify(formData.value.options),
      masterColumns: JSON.stringify(formData.value.masterColumns),
    };
    const result = recordId
      ? await updateGenCodesApi({ ...writeFields, id: recordId })
      : await createGenCodesApi(writeFields);
    if (!detail.id) {
      detail.id = result.id;
      await router.replace(`/dev/gen/config/${result.id}`);
    }
    saved = snapshot(formData.value);
    message.success($t('dev.texts.savedSuccessfully'));
    if (action === 'preview') {
      const data = await previewGenCodeApi(formData.value.id);
      previewFiles.value = data.files;
      previewActiveKey.value = data.files[0]?.name || '';
      previewOpen.value = true;
    } else if (action === 'generate') {
      const data = await executeGenCodeApi(formData.value.id);
      Modal.success({
        title: $t('dev.texts.generatedSuccessfully'),
        content: $t('dev.texts.generatedArg0Files', { arg0: data.files.length }),
        width: 520,
      });
      await loadData();
    }
  } finally {
    loading.value = false;
  }
}

function handleExecute() {
  Modal.confirm({
    title: $t('dev.texts.confirmGeneration'),
    content: $t('dev.texts.generateTheCodeNow'),
    onOk: () => handleSave('generate'),
  });
}

function handleSync(reset: boolean) {
  async function sync() {
    if (locked.value) return;
    loading.value = true;
    try {
      await syncGenColumnsApi(formData.value.id, reset);
      pendingSync = reset ? 'reset' : 'sync';
      message.success(
        reset ? $t('dev.texts.resetSuccessfully') : $t('dev.texts.synchronizedSuccessfully'),
      );
      await loadData();
    } finally {
      loading.value = false;
    }
  }
  if (!reset) return sync();
  Modal.confirm({
    title: $t('dev.texts.confirmReset'),
    content: $t('dev.texts.resettingWillDiscardAllCustomConfigurationContinue'),
    onOk: sync,
  });
}

onMounted(loadData);
useFieldAccess('dev:gen');
</script>

<template>
  <BusinessDataView fill :title="$t('navigation.GenConfig')">
    <template #extra>
      <a-button @click="router.push('/dev/gen')">{{ $t('dev.texts.backToList') }}</a-button>
      <a-button :disabled="locked" @click="handleSave('preview')">{{
        $t('dev.texts.previewCode')
      }}</a-button>
      <a-button :disabled="locked" @click="handleSave('save')">{{
        $t('dev.texts.saveConfigurationOnly')
      }}</a-button>
      <a-button type="primary" :disabled="locked" @click="handleExecute">{{
        $t('dev.texts.generate')
      }}</a-button>
    </template>
    <a-spin :spinning="loading">
      <a-button v-if="loadFailed" :loading="loading" @click="loadData">{{
        $t('common.refresh')
      }}</a-button>
      <a-tabs v-else v-model:active-key="activeTab" :inert="loading">
        <!-- Basic information -->
        <a-tab-pane key="basic" :tab="$t('dev.texts.basicInformation')">
          <a-form label-align="left" :label-col="{ flex: '92px' }" :wrapper-col="{ flex: '1' }">
            <!-- Basic settings -->
            <section>
              <h2 class="mb-3 text-base font-semibold">{{ $t('dev.texts.basicSettings') }}</h2>
              <a-row :gutter="16">
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.generationType')" data-field="genType">
                    <a-select
                      v-model:value="formData.genType"
                      @change="setTree($event)"
                      :options="selects.genTypes"
                    />
                  </a-form-item>
                </a-col>
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.entityName')" data-field="varName">
                    <a-input :value="formData.varName" readonly />
                  </a-form-item>
                  <a-form-item :label="$t('dev.texts.moduleName')" data-field="moduleName">
                    <a-input v-model:value="formData.moduleName" :disabled="!!formData.id" />
                  </a-form-item>
                </a-col>
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.database')">
                    <a-input :value="formData.dbName" disabled />
                  </a-form-item>
                </a-col>
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.databaseTable2')">
                    <a-input :value="`${formData.tableName} (${formData.tableComment})`" disabled />
                  </a-form-item>
                </a-col>
              </a-row>
            </section>

            <!-- Tree-table configuration, shown only for tree tables -->
            <section v-if="formData.genType === 11" class="mt-6">
              <h2 class="mb-3 text-base font-semibold">
                {{ $t('dev.texts.treeTableConfiguration') }}
              </h2>
              <a-row :gutter="16">
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.treeTitleField')" required>
                    <a-select
                      v-model:value="formData.options.tree.titleColumn"
                      :options="treeFields(formData.masterColumns, false)"
                      :placeholder="$t('dev.texts.select')"
                    />
                  </a-form-item>
                </a-col>
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.parentId')" required>
                    <a-select
                      :value="formData.options.tree.pidColumn || undefined"
                      :options="treeFields(formData.masterColumns, true)"
                      @update:value="setTree(formData.genType, $event)"
                    />
                  </a-form-item>
                </a-col>
              </a-row>
            </section>

            <!-- Advanced settings -->
            <section class="mt-6">
              <h2 class="mb-3 text-base font-semibold">{{ $t('dev.texts.advancedSettings') }}</h2>
              <a-checkbox-group
                v-model:value="formData.options.autoOps"
                :options="autoOpsOptions"
              />
            </section>

            <!-- Menu configuration -->
            <section class="mt-6">
              <h2 class="mb-3 text-base font-semibold">{{ $t('dev.texts.menuConfiguration') }}</h2>
              <a-row :gutter="16">
                <a-col :sm="8" :xs="24">
                  <a-form-item :label="$t('dev.texts.parentMenu')">
                    <a-tree-select
                      v-model:value="formData.options.menu.pid"
                      :tree-data="menuTree"
                      allow-clear
                      :placeholder="$t('dev.texts.selectAParentMenu')"
                      show-search
                      style="width: 100%"
                      tree-node-filter-prop="title"
                      @change="handleParentMenuChange"
                    />
                  </a-form-item>
                </a-col>
                <a-col :sm="8" :xs="24">
                  <a-form-item :label="$t('dev.texts.menuName')">
                    <a-input v-model:value="formData.options.menu.name" />
                  </a-form-item>
                </a-col>
                <a-col :sm="8" :xs="24">
                  <a-form-item :label="$t('dev.texts.menuIcon')">
                    <IconPicker
                      v-model="formData.options.menu.icon"
                      :page-size="48"
                      prefix="lucide"
                    />
                  </a-form-item>
                </a-col>
              </a-row>
            </section>
          </a-form>
        </a-tab-pane>

        <!-- Main-table fields -->
        <a-tab-pane key="columns" :tab="$t('dev.texts.mainTableFields')">
          <div class="mb-4">
            <a-space>
              <a-button danger :disabled="locked || !formData.id" @click="handleSync(true)">
                {{ $t('dev.texts.resetFields') }}
              </a-button>
              <a-button :disabled="locked || !formData.id" @click="handleSync(false)">
                {{ $t('dev.texts.synchronizeFields') }}
              </a-button>
            </a-space>
          </div>
          <a-table
            :columns="masterColumns"
            :data-source="formData.masterColumns"
            :pagination="false"
            :scroll="{ x: 1800 }"
            row-key="id"
            size="small"
          >
            <!-- Custom grid-column header -->
            <template #headerCell="{ column }">
              <template v-if="column.key === 'formGridSpan'">
                <div style="display: flex; gap: 4px; align-items: center">
                  <span>{{ $t('dev.texts.grid') }}</span>
                  <a-select
                    v-model:value="formData.options.presetStep.formGridCols"
                    @change="setGrid"
                    :options="gridColsOptions"
                    size="small"
                    style="width: 110px"
                    @click.stop
                  />
                </div>
              </template>
            </template>
            <template #bodyCell="{ column, record }">
              <!-- Read-only field name -->
              <template v-if="column.dataIndex === 'name'">
                {{ record.name }}
              </template>
              <!-- Field description -->
              <template v-else-if="column.dataIndex === 'dc'">
                <a-input v-model:value="record.dc" size="small" />
              </template>
              <!-- Editable -->
              <template v-else-if="column.dataIndex === 'isEdit'">
                <a-checkbox
                  v-if="!isManagedColumn(record.name)"
                  :checked="record.isEdit"
                  @update:checked="setEditable(record, $event)"
                />
              </template>
              <!-- Required -->
              <template v-else-if="column.dataIndex === 'required'">
                <a-checkbox v-model:checked="record.required" />
              </template>
              <!-- Unique -->
              <template v-else-if="column.dataIndex === 'unique'">
                <a-checkbox
                  v-model:checked="record.unique"
                  :title="$t('dev.texts.uniqueIndexRequired')"
                />
              </template>
              <!-- Form component -->
              <template v-else-if="column.dataIndex === 'formMode'">
                <a-select
                  :value="record.formMode || undefined"
                  :options="controlOptions(record, formData.genType, selects.formModes)"
                  @update:value="
                    changeControl(record, $event, formData.genType, formData.tableName)
                  "
                  size="small"
                  style="width: 100%"
                />
              </template>
              <template v-else-if="column.dataIndex === 'props'">
                <a-popover trigger="click" placement="bottom">
                  <template #content>
                    <a-form class="w-72" :label-col="{ span: 9 }" size="small">
                      <ControlProperties :column="record" @update:props="record.props = $event" />
                    </a-form>
                  </template>
                  <a-button size="small" type="link">{{ $t('dev.texts.formProperties') }}</a-button>
                </a-popover>
              </template>
              <template v-else-if="column.dataIndex === 'dictType'">
                <a-select
                  v-if="controls[record.formMode]?.source === 'dict'"
                  :value="record.dictType || undefined"
                  :options="selects.dictTypes"
                  :placeholder="$t('dev.texts.required')"
                  aria-required="true"
                  allow-clear
                  show-search
                  option-filter-prop="label"
                  size="small"
                  style="width: 100%"
                  @update:value="record.dictType = $event ?? ''"
                />
              </template>
              <template v-else-if="column.dataIndex === 'refTable'">
                <a-select
                  v-if="showReference(record)"
                  :value="record.refTable || undefined"
                  :options="
                    referenceTableOptions(
                      record,
                      formData.tableName,
                      selects.refTables,
                      formData.genType,
                    )
                  "
                  :placeholder="$t('dev.texts.required')"
                  aria-required="true"
                  allow-clear
                  data-test="ref-table"
                  show-search
                  size="small"
                  style="width: 100%"
                  @update:value="
                    changeReference(record, $event ?? '', formData.genType, formData.tableName)
                  "
                />
              </template>
              <!-- Validation rule -->
              <template v-else-if="column.dataIndex === 'formRole'">
                <a-select
                  v-model:value="record.formRole"
                  :options="formRoleOptions(record, selects.formRoles)"
                  :disabled="formRoleOptions(record, selects.formRoles).length <= 1"
                  size="small"
                  style="width: 100%"
                />
              </template>
              <!-- Form grid span -->
              <template v-else-if="column.dataIndex === 'formGridSpan'">
                <a-select
                  v-model:value="record.formGridSpan"
                  :options="formGridSpanOptions"
                  size="small"
                  style="width: 100%"
                />
              </template>
              <!-- List visibility -->
              <template v-else-if="column.dataIndex === 'isList'">
                <a-checkbox
                  v-model:checked="record.isList"
                  :disabled="record.formMode === 'Json'"
                />
              </template>
              <!-- Export inclusion -->
              <template v-else-if="column.dataIndex === 'isExport'">
                <a-checkbox v-model:checked="record.isExport" />
              </template>
              <!-- Sortable -->
              <template v-else-if="column.dataIndex === 'isSort'">
                <a-checkbox v-model:checked="record.isSort" />
              </template>
              <!-- Query field -->
              <template v-else-if="column.dataIndex === 'isQuery'">
                <a-checkbox
                  v-model:checked="record.isQuery"
                  :disabled="!queryModes(record.formMode).length"
                />
              </template>
              <!-- Query condition -->
              <template v-else-if="column.dataIndex === 'queryWhere'">
                <a-select
                  v-model:value="record.queryWhere"
                  :disabled="!queryModes(record.formMode).length"
                  :options="queryOptions(record.formMode, selects.queryWheres)"
                  size="small"
                  style="width: 100%"
                />
              </template>
              <!-- Column alignment -->
              <template v-else-if="column.dataIndex === 'align'">
                <a-select
                  v-model:value="record.align"
                  :options="selects.tableAligns"
                  size="small"
                  style="width: 100%"
                />
              </template>
              <!-- Column width -->
              <template v-else-if="column.dataIndex === 'width'">
                <a-input-number
                  :value="record.width"
                  :precision="0"
                  @update:value="record.width = $event ?? 0"
                  :max="2000"
                  :min="0"
                  size="small"
                  style="width: 100%"
                />
              </template>
            </template>
          </a-table>
        </a-tab-pane>
      </a-tabs>
    </a-spin>

    <!-- Code preview modal -->
    <a-modal
      v-model:open="previewOpen"
      :footer="null"
      :title="$t('dev.texts.codePreview')"
      width="900px"
    >
      <a-tabs v-model:active-key="previewActiveKey">
        <a-tab-pane v-for="file in previewFiles" :key="file.name" :tab="file.name">
          <div class="mb-2 text-xs text-gray-500">{{ file.path }}</div>
          <pre
            class="max-h-[500px] overflow-auto rounded bg-gray-50 p-4"
            dir="ltr"
          ><code>{{ file.content }}</code></pre>
        </a-tab-pane>
      </a-tabs>
    </a-modal>
  </BusinessDataView>
</template>
