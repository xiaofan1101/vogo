<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { TenantPackageApi } from '#/api/tenant/package';

import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteTenantPackageApi,
  getTenantPackageListApi,
  previewTenantPackageSyncApi,
  setTenantPackageStatusApi,
  syncTenantPackageApi,
} from '#/api/tenant/package';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { createManualOrderColumn } from '#/utils/manual-order-column';

import PackageEdit from './edit.vue';

defineOptions({ name: 'TenantPackage' });
const { listExport, setListExport } = useListExport();
const loading = ref(false);
const dataSource = ref<TenantPackageApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<TenantPackageApi.Item | undefined>();
const syncPreviewOpen = ref(false);
const syncPreview = ref<TenantPackageApi.SyncPreview>();
const syncRecord = ref<TenantPackageApi.Item>();
const removeMissing = ref(false);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: '',
  code: '',
  status: undefined as number | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('tenant.package.name'),
    width: LIST_WIDTH.name,
  },
  { dataIndex: 'code', ellipsis: true, title: $t('tenant.package.code'), width: 180 },
  {
    dataIndex: 'maxUsers',
    align: 'right' as const,
    title: $t('tenant.package.maxUsers'),
    width: 130,
  },
  {
    dataIndex: 'maxStorage',
    align: 'right' as const,
    title: $t('tenant.package.maxStorage'),
    width: 150,
  },
  {
    dataIndex: 'monthlyPriceCents',
    align: 'right' as const,
    title: $t('tenant.package.monthlyPrice'),
    width: 110,
  },
  { dataIndex: 'allowCustomBrand', title: $t('tenant.package.customBrand'), width: 140 },
  {
    dataIndex: 'tenantCount',
    align: 'right' as const,
    title: $t('tenant.package.tenantCount'),
    width: 120,
  },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: LIST_WIDTH.status },
  createManualOrderColumn(),
  ...createAuditColumns(),
  createActionColumn(3),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<TenantPackageApi.Item>({
  deleteRequest: deleteTenantPackageApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setTenantPackageStatusApi(ids, enabled ? 1 : 2),
});

/** Format storage capacity. */
function formatStorage(mb: number): string {
  if (mb === 0) return $t('tenant.common.unlimited');
  if (mb >= 1024) return `${(mb / 1024).toFixed(1)} GB`;
  return `${mb} MB`;
}

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      name: applied.value.name || undefined,
      code: applied.value.code || undefined,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.status,
    };
    const data = await getTenantPackageListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('tenant_package', listParams, data);

    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

function handleTableChange(pag: TablePaginationConfig) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  loadData();
}

const {
  sorting,
  applied,
  refresh,
  search: handleSearch,
} = useListQuery({
  filters: () => searchForm,
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

function handleReset() {
  sorting.reset();
  searchForm.name = '';
  searchForm.code = '';
  searchForm.status = undefined;
  handleSearch();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: TenantPackageApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

async function handleSyncPreview(record: TenantPackageApi.Item) {
  syncRecord.value = record;
  removeMissing.value = false;
  syncPreview.value = await previewTenantPackageSyncApi(record.id);
  syncPreviewOpen.value = true;
}

async function handleSyncSubmit() {
  if (!syncRecord.value) return;
  const res = await syncTenantPackageApi(syncRecord.value.id, removeMissing.value);
  message.success($t('tenant.package.syncCount', { count: res.tenantCount }));
  syncPreviewOpen.value = false;
  await loadData();
}

function handleDelete(record: TenantPackageApi.Item) {
  Modal.confirm({
    content: $t('tenant.package.deleteConfirm', { name: record.name }),
    title: $t('tenant.package.confirmDelete'),
    async onOk() {
      await deleteTenantPackageApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('tenant.common.operationSuccess'));
      await loadData();
    },
  });
}

async function handleStatusChange(record: TenantPackageApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setTenantPackageStatusApi([record.id], status);
    record.status = status;
    message.success($t('tenant.common.operationSuccess'));
  } catch {
    // Keep the original status when the request fails.
  }
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadData();
});

function handleDataViewChange() {
  sorting.reset(true);
  listExport.value = undefined;
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

useFieldAccess('tenant:package');
function moreActions(record: TenantPackageApi.Item) {
  return [
    {
      key: 'sync-preview',
      access: 'tenant:package:sync-preview',
      label: $t('tenant.package.sync'),
      run: () => handleSyncPreview(record),
    },
    {
      key: 'delete',
      access: 'tenant:package:delete',
      label: $t('tenant.common.delete'),
      run: () => handleDelete(record),
      danger: true,
    },
  ];
}
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('tenant.package.title')"
    resource="tenant:package"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('tenant.package.name')" data-field="name" data-field-query>
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :placeholder="$t('tenant.package.validateName')"
          />
        </a-form-item>
        <a-form-item :label="$t('tenant.package.code')" data-field="code" data-field-query>
          <a-input
            v-model:value="searchForm.code"
            allow-clear
            :placeholder="$t('tenant.package.validateCode')"
          />
        </a-form-item>
        <a-form-item :label="$t('tenant.common.status')" data-field="status" data-field-query>
          <DictSelect
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('tenant.common.select')"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <ListCreateButton v-access:code="'tenant:package:edit'" @click="handleAdd">
        {{ $t('tenant.package.new') }}
      </ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="tenant:package:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="tenant:package:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="tenantPackage"
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showSizeChanger: true,
      }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'maxUsers'">
          {{ record.maxUsers === 0 ? $t('tenant.common.unlimited') : record.maxUsers }}
        </template>
        <template v-if="column.dataIndex === 'maxStorage'">
          {{ formatStorage(record.maxStorage) }}
        </template>
        <template v-if="column.dataIndex === 'monthlyPriceCents'">
          ¥{{ (record.monthlyPriceCents / 100).toFixed(2) }}
        </template>
        <template v-if="column.dataIndex === 'allowCustomBrand'">
          <a-tag :color="record.allowCustomBrand ? 'green' : 'default'">
            {{
              $t(
                record.allowCustomBrand
                  ? 'tenant.package.customBrandAllowed'
                  : 'tenant.package.platformBrandOnly',
              )
            }}
          </a-tag>
        </template>
        <template v-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'tenant:package:edit'"
            :checked="record.status === 1"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'handleEdit',
              label: $t('tenant.common.edit'),
              access: 'tenant:package:edit',
              run: () => handleEdit(record),
            },
            ...moreActions(record as TenantPackageApi.Item),
          ]"
        />
      </template>
    </a-table>

    <PackageEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    <a-modal centered v-model:open="syncPreviewOpen" :title="$t('tenant.package.syncTitle')">
      <a-descriptions :column="1" bordered size="small">
        <a-descriptions-item :label="$t('tenant.common.package')">
          {{ syncRecord?.name }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('tenant.package.version')">
          {{ syncPreview?.packageVersion }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('tenant.package.tenantCount')">
          {{ $t('tenant.package.tenantCountValue', { count: syncPreview?.tenantCount ?? 0 }) }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('tenant.package.menuCount')">
          {{ $t('tenant.package.menuCountValue', { count: syncPreview?.menuCount ?? 0 }) }}
        </a-descriptions-item>
      </a-descriptions>
      <a-checkbox v-model:checked="removeMissing" class="mt-4">
        {{ $t('tenant.package.removeMissing') }}
      </a-checkbox>
      <template #footer>
        <a-button @click="syncPreviewOpen = false">{{ $t('tenant.common.cancel') }}</a-button>
        <a-button v-access:code="'tenant:package:sync'" type="primary" @click="handleSyncSubmit">
          {{ $t('tenant.common.confirm') }}
        </a-button>
      </template>
    </a-modal>
  </BusinessDataView>
</template>
