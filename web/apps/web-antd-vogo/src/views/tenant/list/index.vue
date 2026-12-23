<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { TenantPackageApi } from '#/api/tenant/package';
import type { TenantApi } from '#/api/tenant/tenant';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import { getTenantPackageListApi } from '#/api/tenant/package';
import {
  archiveTenantApi,
  batchSetTenantStatusApi,
  deleteTenantApi,
  getTenantListApi,
  setPlatformMaintenanceApi,
  setTenantMaintenanceApi,
  setTenantStatusApi,
} from '#/api/tenant/tenant';
import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { interfaceNow, parseInterfaceTime } from '#/utils/interface-time';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { joinList } from '#/utils/list-text';

import TenantDetail from '../detail/index.vue';
import TenantEdit from './edit.vue';
import {
  canArchive,
  canToggleMaintenance,
  deleteBlockedReason,
  maintenanceDetail,
} from './maintenance';
import TenantProvisioningPanel from './provisioning-panel.vue';
import TenantPurgedList from './purged-tenants.vue';
import TenantRenew from './renew-tenant.vue';
import TenantResetAdminPassword from './reset-admin-password.vue';

defineOptions({ name: 'TenantList' });
const { listExport, setListExport } = useListExport();
const loading = ref(false);
const dataSource = ref<TenantApi.Item[]>([]);
/** 平台整体维护：平台租户以外的全部租户只能查看、不能修改；不在维护中时为空。 */
const platformMaintenance = ref<{ startedAt: string; startedByName: string }>();
const editOpen = ref(false);
const editRecord = ref<TenantApi.EditRecord | undefined>();
/** 重新开通的已清除租户：新增表单预填它的租户号和名称。 */
const reprovisionTenant = ref<TenantApi.PurgedItem>();
const purgedOpen = ref(false);
const detailOpen = ref(false);
const detailTenantId = ref<string>();
const renewOpen = ref(false);
const resetAdminOpen = ref(false);
const resetAdminTenant = ref<TenantApi.Item>();
const renewTenant = ref<TenantApi.Item>();
const packageOptions = ref<TenantPackageApi.Item[]>([]);
/** 新增或编辑租户成功后加一，创建中的租户列表随之重新读取。 */
const provisionRefreshKey = ref(0);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  contactName: '',
  id: '',
  name: '',
  packageId: undefined as string | undefined,
  status: undefined as number | undefined,
});

const statusMap = computed<Record<number, { color: string; text: string }>>(() => ({
  1: { color: 'green', text: $t('tenant.common.enabled') },
  2: { color: 'red', text: $t('tenant.common.disabled') },
  3: { color: 'orange', text: $t('tenant.status.expired') },
}));

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('tenant.list.name'),
    width: LIST_WIDTH.tenantName,
  },
  { dataIndex: 'id', ellipsis: true, title: $t('tenant.common.tenantId'), width: LIST_WIDTH.id },
  { dataIndex: 'domain', ellipsis: true, title: $t('tenant.list.domain'), width: 240 },
  { dataIndex: 'packageName', title: $t('tenant.common.package'), width: LIST_WIDTH.packageName },
  { dataIndex: 'contactName', title: $t('tenant.list.contactName'), width: LIST_WIDTH.personName },
  { dataIndex: 'contactPhone', title: $t('tenant.list.contactPhone'), width: LIST_WIDTH.phone },
  { dataIndex: 'expireAt', title: $t('tenant.list.expireAt'), width: LIST_WIDTH.dateTime },
  { dataIndex: 'maintenance', title: $t('listColumns.maintenance'), width: 140 },
  { dataIndex: 'archiveState', title: $t('listColumns.archiveState'), width: 150 },
  { dataIndex: 'status', title: $t('tenant.common.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  createActionColumn('business'),
]);

/**
 * Remaining days until expiry, rounded up. The backend returns UTC RFC 3339, which dayjs reads with its offset;
 * a tenant without an expire time never expires.
 */
function getRemainingDays(expireAt: string): number {
  if (!expireAt) return Number.POSITIVE_INFINITY;
  return Math.ceil(parseInterfaceTime(expireAt).diff(interfaceNow()) / 86_400_000);
}

/**
 * 能不能手动启停：和后端同一条规则，平台租户不行，只能在启用、停用之间切换，已过期的租户要先续费。
 */
function canSwitchStatus(row: TenantApi.Item): boolean {
  return row.id !== 'default' && [1, 2].includes(row.status) && getRemainingDays(row.expireAt) > 0;
}

/** Get the expiration date color. */
function getExpireColor(expireAt: string): string {
  const days = getRemainingDays(expireAt);
  if (days < 0) return 'red';
  if (days <= 7) return 'orange';
  return '';
}

async function loadPackageOptions() {
  try {
    const data = await getTenantPackageListApi({ page: 1, pageSize: 1000 });
    packageOptions.value = data.items;
  } catch {
    // Keep the page usable when package options fail to load.
  }
}

const { hasAccessByCodes } = useAccess();
const canBatchStatus = computed(() => hasAccessByCodes(['tenant:batch-status']));
const {
  clearSelection,
  handleBatchStatus,
  loadingAction,
  rowSelection,
  selectedRows,
  selectedIds,
} = useTableBatchSelection<TenantApi.Item>({
  getCheckboxProps: (row) => ({ disabled: !canSwitchStatus(row) }),
  statusRequest: (ids, enabled) => batchSetTenantStatusApi(ids, enabled ? 1 : 2),
  onSuccess: loadData,
});

const TENANT_PREVIEW_LIMIT = 3;
const tenantSummary = computed(() => {
  const chosen = selectedRows.value;
  const names = joinList(chosen.slice(0, TENANT_PREVIEW_LIMIT).map((row) => row.name || row.id));
  return chosen.length > TENANT_PREVIEW_LIMIT
    ? $t('operations.common.selectionSummary', { names, count: chosen.length })
    : names;
});

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      contactName: applied.value.contactName || undefined,
      id: applied.value.id || undefined,
      name: applied.value.name || undefined,
      packageId: applied.value.packageId,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.status,
    };
    const data = await getTenantListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('tenant', listParams, data);

    dataSource.value = data.items;
    pagination.total = data.total;
    platformMaintenance.value = data.platformMaintenance
      ? {
          startedAt: data.platformMaintenanceStartedAt,
          startedByName: data.platformMaintenanceStartedByName,
        }
      : undefined;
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
  clearSelection,
  load: loadData,
  pagination,
});

function handleReset() {
  sorting.reset();
  searchForm.name = '';
  searchForm.id = '';
  searchForm.packageId = undefined;
  searchForm.status = undefined;
  searchForm.contactName = '';
  handleSearch();
}

function handleAdd() {
  editRecord.value = undefined;
  reprovisionTenant.value = undefined;
  editOpen.value = true;
}

function handleReprovision(tenant: TenantApi.PurgedItem) {
  editRecord.value = undefined;
  reprovisionTenant.value = tenant;
  editOpen.value = true;
}

function handleEdit(record: TenantApi.Item) {
  editRecord.value = record;
  reprovisionTenant.value = undefined;
  editOpen.value = true;
}

function handleDetail(record: TenantApi.Item) {
  detailTenantId.value = record.id;
  detailOpen.value = true;
}

function handleRenew(record: TenantApi.Item) {
  renewTenant.value = record;
  renewOpen.value = true;
}

function handleResetAdminPassword(record: TenantApi.Item) {
  resetAdminTenant.value = record;
  resetAdminOpen.value = true;
}

function handleDetailEdit(detail: TenantApi.Detail) {
  // Open the edit modal from the details modal.
  editRecord.value = detail;
  reprovisionTenant.value = undefined;
  editOpen.value = true;
}

/** 停用会让整个租户的后台、官网和开放接口都不能访问，先确认；启用直接生效。 */
function handleToggleStatus(record: TenantApi.Item) {
  if (record.status !== 1) return changeStatus(record, 1);
  Modal.confirm({
    content: $t('tenant.list.disableConfirm', { name: record.name }),
    okButtonProps: { danger: true },
    title: $t('tenant.common.disabled'),
    onOk: () => changeStatus(record, 2),
  });
}

async function changeStatus(record: TenantApi.Item, newStatus: number) {
  const label = newStatus === 1 ? $t('tenant.common.enabled') : $t('tenant.common.disabled');
  try {
    await setTenantStatusApi(record.id, newStatus);
    clearSelection();
    record.status = newStatus;
    message.success($t('tenant.common.statusChangeSuccess', { status: label }));
  } catch {
    // Keep the original status when the request fails.
  }
}

/** 设为维护或解除维护：维护期间租户只能查看、不能修改；备份、恢复、归档、删除都要先设维护。 */
function handleToggleMaintenance(record: TenantApi.Item) {
  const entering = !record.maintenance;
  Modal.confirm({
    content: $t(entering ? 'tenant.maintenance.enterConfirm' : 'tenant.maintenance.leaveConfirm', {
      name: record.name,
    }),
    title: $t(entering ? 'tenant.maintenance.enter' : 'tenant.maintenance.leave'),
    async onOk() {
      await setTenantMaintenanceApi(record.id, entering);
      message.success(
        $t(entering ? 'tenant.maintenance.enterSuccess' : 'tenant.maintenance.leaveSuccess'),
      );
      await refresh();
    },
  });
}

/** 平台整体进入维护或解除：平台租户以外的全部租户只能查看、不能修改。 */
function handleTogglePlatformMaintenance() {
  const entering = !platformMaintenance.value;
  Modal.confirm({
    content: $t(
      entering
        ? 'tenant.maintenance.platformEnterConfirm'
        : 'tenant.maintenance.platformLeaveConfirm',
    ),
    title: $t(entering ? 'tenant.maintenance.platformEnter' : 'tenant.maintenance.platformLeave'),
    async onOk() {
      await setPlatformMaintenanceApi(entering);
      message.success(
        $t(entering ? 'tenant.maintenance.enterSuccess' : 'tenant.maintenance.leaveSuccess'),
      );
      await refresh();
    },
  });
}

/** 删除前归档：只排归档就返回，后台做完后列表显示「已归档」，这时才能删除。 */
function handleArchive(record: TenantApi.Item) {
  Modal.confirm({
    content: $t('tenant.deletion.archiveConfirm', { name: record.name }),
    title: $t('tenant.deletion.archive'),
    async onOk() {
      await archiveTenantApi(record.id);
      message.success($t('tenant.deletion.archiveQueued'));
      await refresh();
    },
  });
}

/** 删除租户：这次维护期间归档完成后才能删，删除立即执行；删除后 30 天清除数据，期间可以从归档恢复。 */
function handleDelete(record: TenantApi.Item) {
  Modal.confirm({
    content: $t('tenant.deletion.confirm', { name: record.name }),
    okButtonProps: { danger: true },
    title: $t('tenant.deletion.title'),
    async onOk() {
      await deleteTenantApi([record.id]);
      message.success($t('tenant.deletion.success'));
      await refresh();
    },
  });
}

function handleSuccess() {
  provisionRefreshKey.value++;
  void refresh();
}

onMounted(() => {
  loadPackageOptions();
  loadData();
});

useFieldAccess('tenant');

function rowActions(record: TenantApi.Item) {
  return [
    { key: 'handleDetail', label: $t('tenant.list.detail'), run: () => handleDetail(record) },
    {
      key: 'handleEdit',
      label: $t('tenant.common.edit'),
      access: 'tenant:edit',
      run: () => handleEdit(record),
    },
    {
      key: 'handleRenew',
      label: $t('tenant.list.renew'),
      access: 'tenant:renew',
      run: () => handleRenew(record),
    },
    {
      key: 'handleToggleStatus',
      label: record.status === 1 ? $t('tenant.common.disabled') : $t('tenant.common.enabled'),
      access: 'tenant:status',
      visible: canSwitchStatus(record),
      danger: record.status === 1,
      run: () => handleToggleStatus(record),
    },
    {
      key: 'handleToggleMaintenance',
      label: record.maintenance ? $t('tenant.maintenance.leave') : $t('tenant.maintenance.enter'),
      access: 'tenant:status',
      visible: Boolean(record.id !== 'default'),
      disabled: !canToggleMaintenance(record),
      testId: 'tenant-maintenance-toggle',
      title: canToggleMaintenance(record) ? '' : $t('tenant.deletion.taskRunningHint'),
      run: () => handleToggleMaintenance(record),
    },
    {
      key: 'handleResetAdminPassword',
      label: $t('system.texts.resetPassword'),
      access: 'tenant:admin-password:reset',
      visible: Boolean(record.id !== 'default'),
      title: $t('tenant.list.resetAdminPasswordTitle'),
      run: () => handleResetAdminPassword(record),
    },
    {
      key: 'handleArchive',
      label: $t('tenant.deletion.archive'),
      access: 'tenant:delete',
      visible: Boolean(record.maintenance && canArchive(record)),
      testId: 'tenant-archive',
      run: () => handleArchive(record),
    },
    {
      key: 'handleDelete',
      label: $t('tenant.deletion.action'),
      access: 'tenant:delete',
      visible: Boolean(record.maintenance),
      danger: true,
      disabled: Boolean(deleteBlockedReason(record)),
      testId: 'tenant-delete',
      title: deleteBlockedReason(record),
      run: () => handleDelete(record),
    },
  ];
}
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('tenant.list.title')"
    resource="tenant"
    :resources="['tenant', 'tenant:quota']"
    @restored="refresh"
    @open-deleted="clearSelection"
  >
    <template v-if="canBatchStatus" #batch>
      <TableBatchActions
        allow-status
        status-access-code="tenant:batch-status"
        :loading-action="loadingAction"
        :selected-count="selectedIds.length"
        :confirm-detail="tenantSummary"
        :enable-disabled="selectedRows.some((row) => row.status !== 2)"
        :disable-disabled="selectedRows.some((row) => row.status !== 1)"
        :busy="loading"
        @clear="clearSelection"
        @enable="handleBatchStatus(true)"
        @disable="handleBatchStatus(false)"
      />
    </template>
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('tenant.list.name')" data-field="name" data-field-query>
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :placeholder="$t('tenant.list.validateName')"
          />
        </a-form-item>
        <a-form-item :label="$t('tenant.common.tenantId')" data-field="id" data-field-query>
          <a-input
            v-model:value="searchForm.id"
            allow-clear
            :placeholder="$t('tenant.list.validateTenantId')"
          />
        </a-form-item>
        <a-form-item :label="$t('tenant.common.package')" data-field="packageId" data-field-query>
          <a-select
            v-model:value="searchForm.packageId"
            :style="{ width: '160px' }"
            allow-clear
            :placeholder="$t('tenant.list.validatePackage')"
          >
            <a-select-option v-for="pkg in packageOptions" :key="pkg.id" :value="pkg.id">
              {{ pkg.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('tenant.common.status')" data-field="status" data-field-query>
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('tenant.common.select')"
          >
            <a-select-option :value="1">{{ $t('tenant.common.enabled') }}</a-select-option>
            <a-select-option :value="2">{{ $t('tenant.common.disabled') }}</a-select-option>
            <a-select-option :value="3">{{ $t('tenant.status.expired') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item
          :label="$t('tenant.list.contactName')"
          data-field="contactName"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.contactName"
            allow-clear
            :placeholder="$t('tenant.list.validateContact')"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <a-tooltip
        :title="
          platformMaintenance
            ? maintenanceDetail({
                maintenanceStartedAt: platformMaintenance.startedAt,
                maintenanceStartedByName: platformMaintenance.startedByName,
              })
            : $t('tenant.maintenance.platformDescription')
        "
      >
        <a-button
          v-access:code="'tenant:status'"
          :danger="!platformMaintenance"
          data-test="platform-maintenance-toggle"
          @click="handleTogglePlatformMaintenance"
        >
          {{
            platformMaintenance
              ? $t('tenant.maintenance.platformLeave')
              : $t('tenant.maintenance.platformEnter')
          }}
        </a-button>
      </a-tooltip>
      <a-button v-access:code="'tenant:edit'" @click="purgedOpen = true">
        {{ $t('tenant.list.purgedTenants') }}
      </a-button>

      <ListCreateButton v-access:code="'tenant:edit'" @click="handleAdd">
        {{ $t('tenant.list.create') }}
      </ListCreateButton></template
    >
    <TenantProvisioningPanel :refresh-key="provisionRefreshKey" @completed="loadData" />
    <a-table
      :sorting="sorting"
      sort-resource="tenant"
      :columns="columns"
      :row-selection="canBatchStatus ? rowSelection : undefined"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showSizeChanger: true,
      }"
      :scroll="{ x: 'max-content' }"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <!-- 租户ID：系统生成，等宽字体显示，带复制按钮 -->
        <template v-if="column.dataIndex === 'id'">
          <a-typography-text class="font-mono" copyable :title="record.id">{{
            record.id
          }}</a-typography-text>
        </template>

        <!-- 域名：没绑定时显示破折号 -->
        <template v-if="column.dataIndex === 'domain'">
          <span :title="record.domain">{{ record.domain || '\u2014' }}</span>
        </template>

        <!-- Package -->
        <template v-if="column.dataIndex === 'packageName'">
          <a-tag class="max-w-full truncate align-middle" color="blue" :title="record.packageName">
            {{ record.packageName }}
          </a-tag>
        </template>

        <!-- Expiration -->
        <template v-if="column.dataIndex === 'expireAt'">
          <span :style="{ color: getExpireColor(record.expireAt) }">
            {{ formatDateTime(record.expireAt) }}
          </span>
          <div v-if="getRemainingDays(record.expireAt) <= 7" class="text-xs">
            <span v-if="getRemainingDays(record.expireAt) < 0" class="text-red-500">
              {{
                $t('tenant.list.daysExpired', {
                  days: Math.abs(getRemainingDays(record.expireAt)),
                })
              }}
            </span>
            <span v-else class="text-orange-500">
              {{ $t('tenant.list.daysRemaining', { days: getRemainingDays(record.expireAt) }) }}
            </span>
          </div>
        </template>

        <!-- Status -->
        <template v-if="column.dataIndex === 'status'">
          <a-tag :color="statusMap[record.status as number]?.color">
            {{ statusMap[record.status as number]?.text }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'maintenance'">
          <a-tooltip v-if="record.maintenance" :title="maintenanceDetail(record as TenantApi.Item)">
            <a-tag color="orange" data-test="tenant-maintenance">
              {{ $t('tenant.maintenance.tag') }}
            </a-tag>
          </a-tooltip>
          <template v-else>—</template>
        </template>
        <template v-else-if="column.dataIndex === 'archiveState'">
          <a-tag
            v-if="record.archiveState === 'archiving'"
            color="processing"
            data-test="tenant-archiving"
          >
            {{ $t('tenant.deletion.archiving') }}
          </a-tag>
          <a-tag
            v-else-if="record.archiveState === 'ready'"
            color="success"
            data-test="tenant-archived"
          >
            {{ $t('tenant.deletion.archived') }}
          </a-tag>
          <a-tooltip v-else-if="record.archiveState === 'failed'" :title="record.archiveError">
            <a-tag color="red" data-test="tenant-archive-failed">
              {{ $t('tenant.deletion.archiveFailed') }}
            </a-tag>
          </a-tooltip>
          <template v-else>—</template>
        </template>

        <!-- Actions -->
        <TableRowActions
          v-if="column.key === 'action'"
          :primary-count="3"
          :items="rowActions(record as TenantApi.Item)"
        />
      </template>
    </a-table>

    <TenantEdit
      v-model:open="editOpen"
      :record="editRecord"
      :reprovision="reprovisionTenant"
      @success="handleSuccess"
    />
    <TenantPurgedList v-model:open="purgedOpen" @reprovision="handleReprovision" />
    <TenantResetAdminPassword v-model:open="resetAdminOpen" :tenant="resetAdminTenant" />
    <TenantDetail
      v-model:open="detailOpen"
      :tenant-id="detailTenantId"
      @edit="handleDetailEdit"
      @status-change="refresh"
    />
    <TenantRenew v-model:open="renewOpen" :tenant="renewTenant" @success="refresh" />
  </BusinessDataView>
</template>
