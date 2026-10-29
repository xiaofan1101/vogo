<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteTenantPackageApi,
  getTenantPackageListApi,
  previewTenantPackageSyncApi,
  setTenantPackageStatusApi,
  syncTenantPackageApi,
  type TenantPackageApi,
} from '#/api/tenant/package';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

import PackageEdit from './edit.vue';

defineOptions({ name: 'TenantPackageManagement' });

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
  { dataIndex: 'name', title: $t('tenant.package.name'), width: 220 },
  { dataIndex: 'code', title: $t('tenant.package.code'), width: 180 },
  { dataIndex: 'maxUsers', title: $t('tenant.package.maxUsers'), width: 110 },
  { dataIndex: 'maxStorage', title: $t('tenant.package.maxStorage'), width: 120 },
  { dataIndex: 'monthlyPriceCents', title: $t('tenant.package.monthlyPrice'), width: 110 },
  { dataIndex: 'allowCustomBrand', title: $t('tenant.package.customBrand'), width: 120 },
  { dataIndex: 'tenantCount', title: $t('tenant.package.tenantCount'), width: 110 },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: 100 },
  { dataIndex: 'sort', title: $t('tenant.common.sort'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('tenant.common.actions'), width: 230 },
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
  try {
    const data = await getTenantPackageListApi({
      name: searchForm.name || undefined,
      code: searchForm.code || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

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
  searchForm.name = '';
  searchForm.code = '';
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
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
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

useFieldAccess('tenant:package');
</script>

<template>
  <BusinessDataView
    :title="$t('tenant.package.title')"
    resource="tenant:package"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline">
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
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('tenant.common.select')"
          >
            <a-select-option :value="1">{{ $t('tenant.package.active') }}</a-select-option>
            <a-select-option :value="2">{{ $t('tenant.common.disabled') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">
            {{ $t('tenant.common.search') }}
          </a-button>
          <a-button class="ml-2" @click="handleReset">{{ $t('tenant.common.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="tenant:package:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="tenant:package:status"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
      <a-button v-access:code="'tenant:package:edit'" type="primary" @click="handleAdd">
        {{ $t('tenant.package.new') }}
      </a-button>
    </template>
    <div class="px-5 pb-5">
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
          showSizeChanger: true,
          showTotal: (total: number) => $t('tenant.list.total', { total }),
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
              v-access:code="'tenant:package:status'"
              :checked="record.status === 1"
              :request="(checked: boolean) => handleStatusChange(record, checked)"
            />
          </template>
          <template v-if="column.key === 'action'">
            <a-button
              v-access:code="'tenant:package:edit'"
              size="small"
              type="link"
              @click="handleEdit(record)"
            >
              {{ $t('tenant.common.edit') }}
            </a-button>
            <a-button
              v-access:code="'tenant:package:sync-preview'"
              size="small"
              type="link"
              @click="handleSyncPreview(record)"
            >
              {{ $t('tenant.package.sync') }}
            </a-button>
            <a-button
              v-access:code="'tenant:package:delete'"
              danger
              size="small"
              type="link"
              @click="handleDelete(record)"
            >
              {{ $t('tenant.common.delete') }}
            </a-button>
          </template>
        </template>
      </a-table>

      <PackageEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
      <a-modal v-model:open="syncPreviewOpen" :title="$t('tenant.package.syncTitle')">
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
    </div>
  </BusinessDataView>
</template>
