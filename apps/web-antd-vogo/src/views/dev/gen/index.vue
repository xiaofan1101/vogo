<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { message, Modal } from 'ant-design-vue';

import {
  deleteGenCodesApi,
  editGenCodesApi,
  type GenApi,
  getGenCodesListApi,
  getGenSelectsApi,
  getGenTableListApi,
} from '#/api/dev/gen';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';

defineOptions({ name: 'CodeGenerator' });

const router = useRouter();

// Select options
const selects = ref<GenApi.SelectsData>({
  genTypes: [],
  formModes: [],
  formRoles: [],
  queryWheres: [],
  tableAligns: [],
  dictTypes: [],
});

// List state
const loading = ref(false);
const dataSource = ref<GenApi.CodesItem[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive<GenApi.ListParams>({
  genType: undefined,
  varName: undefined,
  genStatus: undefined,
});

const columns = computed(() => [
  { dataIndex: 'id', title: 'ID', width: 60 },
  { dataIndex: 'genType', title: $t('dev.texts.generationType'), width: 100 },
  { dataIndex: 'tableName', title: $t('dev.texts.databaseTable2'), width: 160 },
  { dataIndex: 'varName', title: $t('dev.texts.entityName'), width: 140 },
  { dataIndex: 'businessName', title: $t('dev.texts.generationName'), width: 140 },
  { dataIndex: 'genStatus', title: $t('dev.texts.generationStatus'), width: 100 },
  { dataIndex: 'createdAt', title: $t('dev.texts.createdAt'), width: 180 },
  { fixed: 'right' as const, key: 'action', title: $t('dev.texts.actions'), width: 160 },
]);

/** Load generator records. */
async function loadData() {
  loading.value = true;
  try {
    const data = await getGenCodesListApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      genType: searchForm.genType,
      varName: searchForm.varName || undefined,
      genStatus: searchForm.genStatus,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<GenApi.CodesItem>({
  deleteRequest: deleteGenCodesApi,
  onSuccess: loadData,
});

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.genType = undefined;
  searchForm.varName = undefined;
  searchForm.genStatus = undefined;
  pagination.current = 1;
  loadData();
}

/** Resolve a generation type label returned by the API. */
function getGenTypeLabel(value: number): string {
  const item = selects.value.genTypes.find((t) => t.value === value);
  return item?.label || String(value);
}

/** Delete one generator record. */
function handleDelete(record: GenApi.CodesItem) {
  Modal.confirm({
    content: $t('dev.texts.deleteTheGenerationConfigurationForArg0', { arg0: record.varName }),
    title: $t('dev.texts.confirmDeletion'),
    async onOk() {
      await deleteGenCodesApi([record.id]);
      message.success($t('dev.texts.deletedSuccessfully'));
      await loadData();
    },
  });
}

// Generate-now modal
const createOpen = ref(false);
const createLoading = ref(false);
const dbTables = ref<GenApi.TableItem[]>([]);
const createForm = reactive({
  genType: undefined as number | undefined,
  tableName: '',
  moduleName: '',
  businessName: '',
  varName: '',
});

/** Convert snake_case to PascalCase. */
function snakeToPascal(s: string): string {
  return s
    .split('_')
    .map((p) => p.charAt(0).toUpperCase() + p.slice(1))
    .join('');
}

/** Infer the module name from the table-name prefix. */
function inferModuleName(tableName: string): string {
  const prefixMap: Record<string, string> = {
    sys: 'system',
    gen: 'dev',
  };
  const parts = tableName.split('_');
  if (parts.length > 1) {
    const prefix = parts[0]!;
    return prefixMap[prefix] || prefix;
  }
  return '';
}

/** Open the generate-now modal. */
async function openCreateModal() {
  createForm.genType = undefined;
  createForm.tableName = '';
  createForm.moduleName = '';
  createForm.businessName = '';
  createForm.varName = '';
  createOpen.value = true;
  try {
    dbTables.value = await getGenTableListApi();
  } catch {
    // A failed table lookup must not prevent the modal from opening.
  }
}

/** Populate defaults after a database table is selected. */
function handleTableSelect(tableName: string) {
  const table = dbTables.value.find((t) => t.tableName === tableName);
  if (table) {
    createForm.moduleName = inferModuleName(tableName);
    createForm.businessName = table.tableComment;
    createForm.varName = snakeToPascal(tableName);
  }
}

/** Submit the generate-now form. */
async function handleCreateSubmit() {
  if (!createForm.genType) {
    message.warning($t('dev.texts.selectAGenerationType'));
    return;
  }
  if (!createForm.tableName) {
    message.warning($t('dev.texts.selectADatabaseTable'));
    return;
  }
  if (!createForm.moduleName) {
    message.warning($t('dev.texts.enterAModuleName'));
    return;
  }
  if (!createForm.varName) {
    message.warning($t('dev.texts.enterAnEntityName'));
    return;
  }
  createLoading.value = true;
  try {
    const result = await editGenCodesApi({
      genType: createForm.genType,
      tableName: createForm.tableName,
      moduleName: createForm.moduleName,
      businessName: createForm.businessName,
      varName: createForm.varName,
      options: JSON.stringify({
        autoOps: [],
        columnOps: [],
        headOps: [],
        menu: { icon: '', name: createForm.businessName, pid: '0', sort: 0 },
        presetStep: { formGridCols: 2 },
        tree: { styleType: 1, titleColumn: '' },
      }),
    });
    message.success($t('dev.texts.createdSuccessfully'));
    createOpen.value = false;
    router.push(`/dev/gen/config/${result.id}`);
  } finally {
    createLoading.value = false;
  }
}

onMounted(async () => {
  try {
    selects.value = await getGenSelectsApi();
  } catch {
    // A failed option lookup must not prevent the page from loading.
  }
  loadData();
});

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}
</script>

<template>
  <BusinessDataView resource="dev:gen" @restored="loadData" @change="handleDataViewChange">
    <div class="p-4">
      <!-- Search filters -->
      <a-card class="mb-4">
        <a-form layout="inline">
          <a-form-item :label="$t('dev.texts.generationType')">
            <a-select
              v-model:value="searchForm.genType"
              :options="selects.genTypes"
              allow-clear
              :placeholder="$t('dev.texts.select')"
              style="width: 160px"
            />
          </a-form-item>
          <a-form-item :label="$t('dev.texts.entityName')">
            <a-input
              v-model:value="searchForm.varName"
              allow-clear
              :placeholder="$t('dev.texts.enterAnEntityName')"
            />
          </a-form-item>
          <a-form-item :label="$t('dev.texts.generationStatus')">
            <a-select
              v-model:value="searchForm.genStatus"
              allow-clear
              :placeholder="$t('dev.texts.select')"
              style="width: 120px"
            >
              <a-select-option :value="-1">{{ $t('dev.texts.all') }}</a-select-option>
              <a-select-option :value="0">{{ $t('dev.texts.notGenerated') }}</a-select-option>
              <a-select-option :value="1">{{ $t('dev.texts.generated') }}</a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item>
            <a-button type="primary" @click="handleSearch">{{ $t('dev.texts.search') }}</a-button>
            <a-button class="ml-2" @click="handleReset">{{ $t('dev.texts.reset') }}</a-button>
          </a-form-item>
        </a-form>
      </a-card>

      <!-- Actions and generator records -->
      <a-card>
        <div class="mb-4 flex items-center justify-between">
          <span class="text-lg font-medium">{{ $t('dev.texts.codeGeneration') }}</span>
          <a-space>
            <a-button @click="router.push('/dev/gen/visual')">
              {{ $t('dev.texts.visualGenerator') }}
            </a-button>
            <a-button type="primary" @click="openCreateModal">
              {{ $t('dev.texts.generateNow') }}
            </a-button>
          </a-space>
        </div>
        <TableBatchActions
          allow-delete
          delete-access-code="dev:gen:delete"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
        />
        <a-table
          :columns="columns"
          :data-source="dataSource"
          :loading="loading"
          :pagination="{
            current: pagination.current,
            pageSize: pagination.pageSize,
            total: pagination.total,
            showSizeChanger: true,
            showTotal: (total: number) => $t('dev.texts.arg0Items', { arg0: total }),
          }"
          :row-selection="batchRowSelection"
          :scroll="{ x: 1100 }"
          row-key="id"
          size="middle"
          @change="handleTableChange"
        >
          <template #bodyCell="{ column, record }">
            <!-- Generation type -->
            <template v-if="column.dataIndex === 'genType'">
              <a-tag color="blue">{{ getGenTypeLabel(record.genType) }}</a-tag>
            </template>
            <!-- Generation status -->
            <template v-else-if="column.dataIndex === 'genStatus'">
              <a-tag :color="record.genStatus === 1 ? 'green' : 'default'">
                {{
                  record.genStatus === 1 ? $t('dev.texts.generated') : $t('dev.texts.notGenerated')
                }}
              </a-tag>
            </template>
            <!-- Row actions -->
            <template v-else-if="column.key === 'action'">
              <a-button
                size="small"
                type="link"
                @click="router.push(`/dev/gen/config/${record.id}`)"
              >
                {{ $t('dev.texts.generationConfiguration') }}
              </a-button>
              <a-button danger size="small" type="link" @click="handleDelete(record)">
                {{ $t('dev.texts.delete') }}
              </a-button>
            </template>
          </template>
        </a-table>
      </a-card>

      <!-- Generate-now modal -->
      <a-modal
        v-model:open="createOpen"
        :confirm-loading="createLoading"
        :title="$t('dev.texts.generateNow')"
        @ok="handleCreateSubmit"
      >
        <a-form :label-col="{ span: 5 }">
          <a-form-item :label="$t('dev.texts.generationType')" required>
            <a-select
              v-model:value="createForm.genType"
              :options="selects.genTypes"
              :placeholder="$t('dev.texts.selectAGenerationType')"
            />
          </a-form-item>
          <a-form-item :label="$t('dev.texts.databaseTable2')" required>
            <a-select
              v-model:value="createForm.tableName"
              :placeholder="$t('dev.texts.selectADatabaseTable')"
              show-search
              @change="handleTableSelect"
            >
              <a-select-option v-for="t in dbTables" :key="t.tableName" :value="t.tableName">
                {{ t.tableName }} ({{ t.tableComment }})
              </a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('dev.texts.moduleName')" required>
            <a-input
              v-model:value="createForm.moduleName"
              :placeholder="$t('dev.texts.enterAModuleNameSuchAsSystem')"
            />
          </a-form-item>
          <a-form-item :label="$t('dev.texts.businessName')">
            <a-input
              v-model:value="createForm.businessName"
              :placeholder="$t('dev.texts.enterABusinessName')"
            />
          </a-form-item>
          <a-form-item :label="$t('dev.texts.entityName')" required>
            <a-input
              v-model:value="createForm.varName"
              :placeholder="$t('dev.texts.enterAnEntityNameSuchAsSysuser')"
            />
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
