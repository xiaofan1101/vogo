<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { TenantBackupApi } from '#/api/platform/backup';
import type { TenantApi } from '#/api/tenant/tenant';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { formatDateTime } from '@vben/utils';

import { message } from 'ant-design-vue';

import {
  downloadTenantBackupApi,
  exportTenantBackupApi,
  getTenantBackupListApi,
} from '#/api/platform/backup';
import { getTenantListApi } from '#/api/tenant/tenant';
import BusinessDataView from '#/components/business-data-view.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { storageDriverLabel } from '#/utils/code-labels';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';
import { saveStoredFileDownload } from '#/utils/stored-file-download';

import MemberRestoreModal from './member-restore-modal.vue';
import RestoreModal from './restore-modal.vue';

defineOptions({ name: 'TenantBackup' });
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('tenantBackup', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'type', label: $t('listFilter.backupType') },
]);

const loading = ref(false);
const items = ref<TenantBackupApi.Item[]>([]);
// 租户下拉按名称远程搜索，每次最多列 TENANT_SEARCH_SIZE 个：一次拉全部租户时，超过列表接口上限的租户选不到。
// 搜索失败（例如没有租户列表权限）不影响备份列表，列表里的租户名称由备份列表接口带出。
const TENANT_SEARCH_SIZE = 20;
const tenantOptions = ref<TenantApi.Item[]>([]);
const tenantSearching = ref(false);
let tenantSearchVersion = 0;
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const filters = reactive({
  status: undefined as string | undefined,
  tenantId: undefined as string | undefined,
});
const createOpen = ref(false);
const createForm = reactive({
  remark: '',
  tenantId: undefined as string | undefined,
});
const restoreOpen = ref(false);
const restoreRecord = ref<TenantBackupApi.Item>();
const memberRestoreOpen = ref(false);
const memberRestoreRecord = ref<TenantBackupApi.Item>();

const columns = computed(() => [
  {
    fixed: 'left' as const,
    key: 'tenantName',
    title: $t('tenant.list.name'),
    width: LIST_WIDTH.tenantName,
  },
  { dataIndex: 'tenantId', title: $t('tenant.common.tenantId'), width: LIST_WIDTH.id },
  { dataIndex: 'type', title: $t('tenant.backup.type'), width: 100 },
  { dataIndex: 'driver', title: $t('tenant.backup.driver'), width: 140 },
  { dataIndex: 'size', align: 'right' as const, title: $t('tenant.backup.size'), width: 110 },
  { key: 'fileName', title: $t('tenant.backup.fileName'), width: 260 },
  {
    align: 'right' as const,
    dataIndex: 'attempts',
    title: $t('tenant.backup.attempts'),
    width: 120,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'startedAt',
    title: $t('system.texts.startTime'),
    width: LIST_WIDTH.dateTime,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'finishedAt',
    title: $t('operations.export.fields.finishedAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'nextAttemptAt', title: $t('listColumns.retryAt'), width: LIST_WIDTH.dateTime },
  { dataIndex: 'error', title: $t('operations.common.error'), width: 280 },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: 110 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('tenant.backup.submittedAt'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(3, 230),
]);

const statusMap = computed<Record<string, { color: string; text: string }>>(() => ({
  failed: { color: 'red', text: $t('tenant.common.failed') },
  queued: { color: 'blue', text: $t('tenant.backup.queued') },
  running: { color: 'orange', text: $t('tenant.backup.running') },
  success: { color: 'green', text: $t('tenant.common.success') },
}));

function formatSize(size: number): string {
  if (size >= 1024 * 1024) return `${(size / 1024 / 1024).toFixed(2)} MB`;
  if (size >= 1024) return `${(size / 1024).toFixed(2)} KB`;
  return `${size} B`;
}

async function searchTenants(keyword = '') {
  const version = ++tenantSearchVersion;
  tenantSearching.value = true;
  try {
    const res = await getTenantListApi({
      name: keyword.trim() || undefined,
      page: 1,
      pageSize: TENANT_SEARCH_SIZE,
    });
    if (version === tenantSearchVersion) tenantOptions.value = res.items;
  } catch {
    // 请求层已提示错误；下拉框保留已有的选项。
  } finally {
    if (version === tenantSearchVersion) tenantSearching.value = false;
  }
}

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const res = await getTenantBackupListApi({
      ...buildListFilterParams(applied.value.extraFilters),
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.filters.status,
      tenantId: applied.value.filters.tenantId,
    });
    if (!sortRequest.accept()) return;
    items.value = res.items;
    pagination.total = res.total;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

const {
  sorting,
  applied,
  refresh,
  search: handleSearch,
} = useListQuery({
  filters: () => ({ filters, extraFilters }),
  load: loadData,
  pagination,
});

function handleReset() {
  sorting.reset();
  resetListFilters(extraFilters);
  filters.status = undefined;
  filters.tenantId = undefined;
  handleSearch();
}

async function handleCreate() {
  if (!createForm.tenantId) {
    message.warning($t('tenant.backup.selectTenant'));
    return;
  }
  await exportTenantBackupApi(createForm.tenantId, createForm.remark);
  message.success($t('tenant.backup.createSuccess'));
  createOpen.value = false;
  await loadData();
}

function handleRestore(record: TenantBackupApi.Item) {
  restoreRecord.value = record;
  restoreOpen.value = true;
}

function handleMemberRestore(record: TenantBackupApi.Item) {
  memberRestoreRecord.value = record;
  memberRestoreOpen.value = true;
}

async function handleDownload(record: TenantBackupApi.Item) {
  const blob = await downloadTenantBackupApi(record.id);
  const fileName = record.fileName || `${record.id}.zip`;
  await saveStoredFileDownload(blob, fileName);
}

onMounted(async () => {
  void searchTenants();
  await loadData();
});
</script>

<template>
  <BusinessDataView :title="$t('tenant.backup.title')">
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('tenant.common.tenant')">
          <a-select
            v-model:value="filters.tenantId"
            :style="{ width: '180px' }"
            allow-clear
            :filter-option="false"
            :loading="tenantSearching"
            :placeholder="$t('tenant.backup.selectTenant')"
            show-search
            @search="searchTenants"
          >
            <a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">
              {{ tenant.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('tenant.common.status')">
          <a-select
            v-model:value="filters.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('tenant.common.select')"
          >
            <a-select-option value="queued">{{ $t('tenant.backup.queued') }}</a-select-option>
            <a-select-option value="running">{{ $t('tenant.backup.running') }}</a-select-option>
            <a-select-option value="success">{{ $t('tenant.common.success') }}</a-select-option>
            <a-select-option value="failed">{{ $t('tenant.common.failed') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <ListMoreFilters
            :model-value="extraFilters"
            :fields="completeFilterFields"
            @search="handleSearch"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <a-button v-access:code="'tenant:backup:export'" type="primary" @click="createOpen = true">
        {{ $t('tenant.backup.create') }}
      </a-button>
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="tenantBackup"
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showSizeChanger: true,
      }"
      :scroll="{ x: 1520 }"
      row-key="id"
      @change="
        (p: TablePaginationConfig) => {
          pagination.current = p.current || 1;
          pagination.pageSize = p.pageSize || 10;
          loadData();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'tenantName'">
          {{ record.tenantName || '—' }}
        </template>
        <template v-else-if="column.dataIndex === 'type'">
          {{
            ['archive', 'manual'].includes(record.type)
              ? $t(`tenant.backup.types.${record.type}`)
              : record.type
          }}
        </template>
        <template v-else-if="column.key === 'fileName'">
          <span class="font-mono text-xs">{{ record.fileName || '—' }}</span>
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <a-tag :color="statusMap[record.status as string]?.color || 'default'">
            {{ statusMap[record.status as string]?.text || record.status }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'nextAttemptAt'">
          {{
            record.status === 'queued' && record.attempts > 0
              ? formatDateTime(record.nextAttemptAt)
              : '—'
          }}
        </template>
        <template v-else-if="column.dataIndex === 'error'">
          <span :class="record.status === 'failed' ? 'text-red-500' : 'text-amber-600'">{{
            record.error || '—'
          }}</span>
        </template>
        <template v-else-if="column.dataIndex === 'driver'">
          <a-tag>{{ storageDriverLabel(record.driver || 'local') }}</a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'size'">
          {{ formatSize(record.size) }}
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'handleDownload',
              label: $t('tenant.backup.download'),
              access: 'tenant:backup:download',
              disabled: record.status !== 'success',
              run: () => handleDownload(record),
            },
            {
              key: 'handleRestore',
              label: $t('tenant.backup.restore'),
              access: 'tenant:backup:restore',
              visible: Boolean(record.restorable),
              disabled: record.status !== 'success',
              run: () => handleRestore(record),
            },
            {
              key: 'handleMemberRestore',
              label: $t('tenant.backup.memberRestore.action'),
              access: 'tenant:backup:restore',
              visible: Boolean(record.restorable),
              disabled: record.status !== 'success',
              run: () => handleMemberRestore(record),
            },
          ]"
        />
      </template>
    </a-table>

    <a-modal
      centered
      v-model:open="createOpen"
      :ok-text="$t('tenant.backup.start')"
      :title="$t('tenant.backup.createTitle')"
      @ok="handleCreate"
    >
      <a-form layout="vertical">
        <a-form-item :label="$t('tenant.common.tenant')" required>
          <a-select
            v-model:value="createForm.tenantId"
            :filter-option="false"
            :loading="tenantSearching"
            :placeholder="$t('tenant.backup.selectTenant')"
            show-search
            @search="searchTenants"
          >
            <a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">
              {{ tenant.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('tenant.common.remark')">
          <a-textarea v-model:value="createForm.remark" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>

    <RestoreModal v-model:open="restoreOpen" :record="restoreRecord" @restored="loadData" />
    <MemberRestoreModal v-model:open="memberRestoreOpen" :record="memberRestoreRecord" />
  </BusinessDataView>
</template>
