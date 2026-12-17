<script lang="ts" setup>
import type { TreeSelectProps } from 'ant-design-vue';

import type { GenApi } from '#/api/dev/gen';
import type { MenuApi } from '#/api/system/menu';

import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { IconPicker } from '@vben/common-ui';

import { message, Modal } from 'ant-design-vue';

import {
  editGenCodesApi,
  executeGenCodeApi,
  getGenDetailApi,
  getGenSelectsApi,
  previewGenCodeApi,
  syncGenColumnsApi,
} from '#/api/dev/gen';
import { getMenuListApi } from '#/api/system/menu';
import BusinessDataView from '#/components/business-data-view.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';

defineOptions({ name: 'GenConfig' });

const route = useRoute();
const router = useRouter();
const loading = ref(false);
const activeTab = ref('basic');
const menuTree = ref<TreeSelectProps['treeData']>([]);

// Form data
const formData = ref<GenApi.CodesDetail>({
  id: '',
  genType: 0,
  genTemplate: 0,
  varName: '',
  options: {
    tree: { titleColumn: '', styleType: 1 },
    headOps: [],
    columnOps: [],
    autoOps: [],
    menu: { pid: '0', icon: '', name: '', sort: 0 },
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

// Dictionary options use allowClear instead of an explicit unbound entry.
const dictTypeOptions = computed(() => selects.value.dictTypes);

// 「不是引用」：与后端 generator.RefTableNone 相同，「-」不是合法表名。
const REF_TABLE_NONE = '-';
// 名字符合引用列约定、但不是行引用的列，与后端 generator.IsReferenceCandidate 相同。
const NON_REFERENCE_COLUMNS = new Set(['delete_batch_id', 'id', 'tenant_id']);

// 引用候选列（bigint，名字以 _id 结尾或是 pid）要指定「引用的表」或选「不是引用」；清空表示保存时按推断补上，
// 推断不出时保存会报出列名。是否候选、父表能不能选都以后端的检查为准。
function isReferenceCandidate(column: { goType: string; name: string }) {
  if (column.goType !== 'int64' || NON_REFERENCE_COLUMNS.has(column.name)) {
    return false;
  }
  return column.name === 'pid' || column.name.endsWith('_id');
}

// 「引用的表」的选项：不是引用、本表（父级等自引用），以及后端给出的支持回收站的租户业务表。
const refTableOptions = computed(() => {
  const table = formData.value.tableName;
  const tables = selects.value.refTables;
  const self =
    table && !tables.some((option) => option.value === table)
      ? [{ label: table, value: table }]
      : [];
  return [{ label: $t('dev.texts.notAReference'), value: REF_TABLE_NONE }, ...self, ...tables];
});

// Main-table field names used by the tree-table title selector.
const columnNameOptions = computed(() =>
  formData.value.masterColumns.map((col) => ({
    value: col.name,
    label: `${col.name} (${col.dc || col.name})`,
  })),
);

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
  { dataIndex: 'dictType', title: $t('dev.texts.bindDictionary'), width: 160 },
  { dataIndex: 'refTable', title: $t('dev.texts.referenceTable'), width: 180 },
  { dataIndex: 'formRole', title: $t('dev.texts.validationRule'), width: 120 },
  { dataIndex: 'formGridSpan', key: 'formGridSpan', width: 100 },
  { dataIndex: 'isList', title: $t('dev.texts.list'), width: 50 },
  { dataIndex: 'isExport', title: $t('dev.texts.export'), width: 70 },
  { dataIndex: 'isSort', title: $t('dev.texts.sortOrder'), width: 90 },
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

/** Load generator configuration. */
async function loadData() {
  const id = String(route.params.id);
  if (!id || id === 'undefined') return;
  loading.value = true;
  try {
    const [detail, selectsData, menus] = await Promise.all([
      getGenDetailApi(id),
      getGenSelectsApi(),
      getMenuListApi(),
    ]);
    formData.value = detail;
    selects.value = selectsData;
    menuTree.value = buildMenuTreeData(menus);
    const firstMenuId = findFirstMenuId(menus);
    if (!formData.value.options.menu.pid && firstMenuId !== undefined) {
      formData.value.options.menu.pid = firstMenuId;
    }
  } finally {
    loading.value = false;
  }
}

/** Save generator configuration. */
async function handleSave() {
  loading.value = true;
  try {
    await editGenCodesApi({
      id: formData.value.id,
      genType: formData.value.genType,
      genTemplate: formData.value.genTemplate,
      varName: formData.value.varName,
      dbName: formData.value.dbName,
      tableName: formData.value.tableName,
      tableComment: formData.value.tableComment,
      moduleName: formData.value.moduleName,
      businessName: formData.value.businessName,
      schemaName: formData.value.schemaName,
      options: JSON.stringify(formData.value.options),
      masterColumns: JSON.stringify(formData.value.masterColumns),
    });
    message.success($t('dev.texts.savedSuccessfully'));
  } finally {
    loading.value = false;
  }
}

/** Preview generated code. */
async function handlePreview() {
  await handleSave();
  const data = await previewGenCodeApi(formData.value.id);
  previewFiles.value = data.files;
  previewActiveKey.value = data.files[0]?.name || '';
  previewOpen.value = true;
}

/** Execute code generation. */
function handleExecute() {
  Modal.confirm({
    title: $t('dev.texts.confirmGeneration'),
    content: $t('dev.texts.generateTheCodeNow'),
    async onOk() {
      await handleSave();
      const data = await executeGenCodeApi(formData.value.id);
      Modal.success({
        title: $t('dev.texts.generatedSuccessfully'),
        content: $t('dev.texts.generatedArg0Files', { arg0: data.files.length }),
        width: 520,
      });
      await loadData();
    },
  });
}

/** Synchronize or reset fields. */
function handleSync(reset: boolean) {
  if (reset) {
    Modal.confirm({
      title: $t('dev.texts.confirmReset'),
      content: $t('dev.texts.resettingWillDiscardAllCustomConfigurationContinue'),
      async onOk() {
        await syncGenColumnsApi(formData.value.id, true);
        await loadData();
        message.success($t('dev.texts.resetSuccessfully'));
      },
    });
  } else {
    syncGenColumnsApi(formData.value.id, false).then(async () => {
      await loadData();
      message.success($t('dev.texts.synchronizedSuccessfully'));
    });
  }
}

onMounted(loadData);
useFieldAccess('dev:gen');
</script>

<template>
  <BusinessDataView fill :title="$t('navigation.GenConfig')">
    <template #extra>
      <a-button @click="router.push('/dev/gen')">{{ $t('dev.texts.backToList') }}</a-button>
      <a-button @click="handlePreview">{{ $t('dev.texts.previewCode') }}</a-button>
      <a-button @click="handleSave">{{ $t('dev.texts.saveConfigurationOnly') }}</a-button>
      <a-button type="primary" @click="handleExecute">{{ $t('dev.texts.generate') }}</a-button>
    </template>
    <a-spin :spinning="loading">
      <a-tabs v-model:active-key="activeTab">
        <!-- Basic information -->
        <a-tab-pane key="basic" :tab="$t('dev.texts.basicInformation')">
          <a-form label-align="left" :label-col="{ flex: '92px' }" :wrapper-col="{ flex: '1' }">
            <!-- Basic settings -->
            <section>
              <h2 class="mb-3 text-base font-semibold">{{ $t('dev.texts.basicSettings') }}</h2>
              <a-row :gutter="16">
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.generationType')" data-field="genType">
                    <a-select v-model:value="formData.genType" :options="selects.genTypes" />
                  </a-form-item>
                </a-col>
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.entityName')" data-field="varName">
                    <a-input v-model:value="formData.varName" />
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
                  <a-form-item :label="$t('dev.texts.treeTitleField')">
                    <a-select
                      v-model:value="formData.options.tree.titleColumn"
                      :options="columnNameOptions"
                      :placeholder="$t('dev.texts.select')"
                    />
                  </a-form-item>
                </a-col>
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.treeTableStyle')">
                    <a-radio-group v-model:value="formData.options.tree.styleType">
                      <a-radio :value="1">{{ $t('dev.texts.standardTreeTable') }}</a-radio>
                      <a-radio :value="2">{{ $t('dev.texts.optionStyleTreeTable') }}</a-radio>
                    </a-radio-group>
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
                <a-col :sm="6" :xs="12">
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
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.menuName')">
                    <a-input v-model:value="formData.options.menu.name" />
                  </a-form-item>
                </a-col>
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.menuIcon')">
                    <IconPicker
                      v-model="formData.options.menu.icon"
                      :page-size="48"
                      prefix="lucide"
                    />
                  </a-form-item>
                </a-col>
                <a-col :sm="6" :xs="12">
                  <a-form-item :label="$t('dev.texts.menuOrder')">
                    <a-input-number
                      v-model:value="formData.options.menu.sort"
                      :min="0"
                      style="width: 100%"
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
              <a-button danger @click="handleSync(true)">
                {{ $t('dev.texts.resetFields') }}
              </a-button>
              <a-button @click="handleSync(false)">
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
                <!-- 主键永远不进编辑表单，生成时也会忽略它的可编辑设置。 -->
                <a-checkbox v-model:checked="record.isEdit" :disabled="record.name === 'id'" />
              </template>
              <!-- Required -->
              <template v-else-if="column.dataIndex === 'required'">
                <a-checkbox v-model:checked="record.required" />
              </template>
              <!-- Unique -->
              <template v-else-if="column.dataIndex === 'unique'">
                <a-checkbox v-model:checked="record.unique" />
              </template>
              <!-- Form component -->
              <template v-else-if="column.dataIndex === 'formMode'">
                <a-select
                  v-model:value="record.formMode"
                  :options="selects.formModes"
                  size="small"
                  style="width: 100%"
                />
              </template>
              <!-- Bound dictionary -->
              <template v-else-if="column.dataIndex === 'dictType'">
                <a-select
                  :value="
                    record.dictType === 0 || record.dictType === '0' ? undefined : record.dictType
                  "
                  :options="dictTypeOptions"
                  allow-clear
                  placeholder=""
                  size="small"
                  style="width: 100%"
                  @update:value="(val: any) => (record.dictType = val || '')"
                />
              </template>
              <!-- Referenced table -->
              <template v-else-if="column.dataIndex === 'refTable'">
                <a-select
                  v-if="isReferenceCandidate(record)"
                  :value="record.refTable || undefined"
                  :options="refTableOptions"
                  allow-clear
                  data-test="ref-table"
                  show-search
                  size="small"
                  style="width: 100%"
                  @update:value="(val: any) => (record.refTable = val || '')"
                />
              </template>
              <!-- Validation rule -->
              <template v-else-if="column.dataIndex === 'formRole'">
                <a-select
                  v-model:value="record.formRole"
                  :options="selects.formRoles"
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
                <a-checkbox v-model:checked="record.isList" />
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
                <a-checkbox v-model:checked="record.isQuery" />
              </template>
              <!-- Query condition -->
              <template v-else-if="column.dataIndex === 'queryWhere'">
                <a-select
                  v-model:value="record.queryWhere"
                  :options="selects.queryWheres"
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
                  v-model:value="record.width"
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
