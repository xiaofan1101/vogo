<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { DeptApi } from '#/api/system/dept';
import type { UserApi } from '#/api/system/user';
import type { ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';
import { useUserStore } from '@vben/stores';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import { getDeptListApi } from '#/api/system/dept';
import { getPostListApi } from '#/api/system/post';
import { getRoleListApi } from '#/api/system/role';
import {
  deleteUserApi,
  getUserListApi,
  importUsersApi,
  markUserRestoreRenameHandledApi,
  setUserPasswordChangeRequestApi,
  setUserStatusApi,
  unlockUserApi,
} from '#/api/system/user';
import AccountSecurity from '#/components/account-security/index.vue';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableCellTags from '#/components/table-cell-tags.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { downloadCsv } from '#/utils/csv';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';
import { joinList, withNote } from '#/utils/list-text';

import UserBatchActions from './batch-actions.vue';
import LockDialog from './components/lock-dialog.vue';
import ResetPasswordDialog from './components/reset-password-dialog.vue';
import UserDetail from './detail.vue';
import UserEdit from './edit.vue';
import { importErrorReport, userImportTemplate } from './import-template';
import { useUserFilterFields } from './user-list-filters';
import {
  isManualLockDisabled,
  isUserOperationLocked,
  passwordBlockedReason,
} from './user-operations';

defineOptions({ name: 'UserManagement' });
const { listExport, setListExport } = useListExport();
const { hasAccessByCodes } = useAccess();
// 导出任务要求同时具备创建导出任务和导出用户两个权限，与服务端校验一致。
const { canView, ready: fieldsReady } = useFieldAccess('system:user');
const deptOptions = ref<{ label: string; value: string }[]>([]);
const postOptions = ref<{ label: string; value: string }[]>([]);
const roleOptions = ref<{ label: string; value: string }[]>([]);
const searchableFields = ref<string[]>([]);
const extraFilters = reactive<ListFilterValues>({});
const { completeFilterFields } = useUserFilterFields({
  deptOptions,
  postOptions,
  roleOptions,
  searchableFields,
});

const userStore = useUserStore();
const router = useRouter();
const route = useRoute();

const security = ref<InstanceType<typeof AccountSecurity>>();
const securityOpen = ref(false);
const securityRecord = ref<UserApi.Item>();

function openSecurity(record: UserApi.Item) {
  securityRecord.value = record;
  securityOpen.value = true;
}
const loading = ref(false);
const dataSource = ref<UserApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<undefined | UserApi.Item>();
// 只读详情不需要编辑权限，只能看列表的人也能查看账号的角色与岗位。
const detailOpen = ref(false);
const detailRecord = ref<undefined | UserApi.Item>();

function showDetail(record: UserApi.Item) {
  detailRecord.value = record;
  detailOpen.value = true;
}
const importing = ref(false);
const resetOpen = ref(false);
const resetTarget = ref<UserApi.Item>();
const lockOpen = ref(false);
const lockTarget = ref<UserApi.Item>();
const currentIsPlatformSuperAdmin = computed(() =>
  Boolean(userStore.userInfo?.roles?.includes('superadmin')),
);
const operationContext = computed(() => ({
  currentIsPlatformSuperAdmin: currentIsPlatformSuperAdmin.value,
  currentUserId: userStore.userInfo?.userId,
}));
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  realName: '',
  status: undefined as number | undefined,
  username: '',
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'username',
    ellipsis: true,
    title: $t('system.texts.username'),
    width: LIST_WIDTH.usernameWithBadge,
  },
  {
    dataIndex: 'realName',
    ellipsis: true,
    title: $t('system.texts.name'),
    width: LIST_WIDTH.personName,
  },
  {
    dataIndex: 'deptName',
    ellipsis: true,
    title: $t('identity.employees.accountDepartment'),
    width: LIST_WIDTH.deptName,
  },
  { key: 'roleNames', title: $t('system.texts.role'), width: LIST_WIDTH.roles },
  { key: 'postNames', title: $t('system.texts.post'), width: LIST_WIDTH.postName },
  { dataIndex: 'email', ellipsis: true, title: $t('system.texts.email'), width: LIST_WIDTH.email },
  { key: 'lastLoginAt', title: $t('system.texts.lastLoginAt'), width: LIST_WIDTH.dateTime },
  { dataIndex: 'phone', title: $t('system.texts.mobileNumber'), width: LIST_WIDTH.phone },
  { dataIndex: 'isLocked', title: $t('system.texts.accountLock'), width: 120 },
  { dataIndex: 'lockedUntil', title: $t('system.texts.lockUntil'), width: LIST_WIDTH.dateTime },
  { dataIndex: 'validFrom', title: $t('listFilter.fields.validFrom'), width: LIST_WIDTH.dateTime },
  {
    dataIndex: 'validUntil',
    title: $t('listFilter.fields.validUntil'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  createActionColumn('more'),
]);
const {
  allSelected,
  handleBatchAction,
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedIds: batchSelectedIds,
  selectedRows: batchSelectedRows,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<UserApi.Item>({
  deleteRequest: deleteUserApi,
  getCheckboxProps: (record) => ({
    disabled: isUserOperationLocked(record, operationContext.value),
  }),
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setUserStatusApi(ids, enabled ? 1 : 2),
});

const passwordChangePermission = 'system:user:forcePasswordChange';
// 一次强制改密最多选中的账号数，与后端 UserPasswordChangeRequestReq 的 ids 上限一致。
const PASSWORD_CHANGE_BATCH_LIMIT = 100;

const passwordChangeActions = computed(() => {
  if (!hasAccessByCodes([passwordChangePermission]) || !canView('passwordChangeRequested'))
    return [];
  const blocked =
    batchSelectedIds.value.length > PASSWORD_CHANGE_BATCH_LIMIT
      ? $t('system.user.passwordChange.limit')
      : batchSelectedRows.value
          .map((row) => row && passwordBlockedReason(row, operationContext.value))
          .find(Boolean);
  return [
    {
      key: 'forcePasswordChange',
      label: $t('system.user.passwordChange.batch'),
      title: blocked,
      disabled:
        Boolean(blocked) || !allSelected((row) => row.passwordChangeRequested !== undefined),
      confirm: [
        $t('system.texts.batchSelectedUsersArg0', { arg0: batchSelectedIds.value.length }),
        $t('system.user.passwordChange.requireHint'),
      ].join(' '),
      run: () => handleBatchAction((ids) => setUserPasswordChangeRequestApi(ids, 'require')),
    },
    {
      key: 'cancelPasswordChange',
      label: $t('system.user.passwordChange.cancel'),
      title: blocked,
      disabled:
        Boolean(blocked) || !allSelected((row) => row.passwordChangeRequested !== undefined),
      confirm: [
        $t('system.texts.batchSelectedUsersArg0', { arg0: batchSelectedIds.value.length }),
        $t('system.user.passwordChange.cancelHint'),
      ].join(' '),
      run: () => handleBatchAction((ids) => setUserPasswordChangeRequestApi(ids, 'cancel')),
    },
  ];
});

function handlePasswordChangeRequest(record: UserApi.Item) {
  const cancel = record.passwordChangeRequested;
  const label = cancel
    ? $t('system.user.passwordChange.cancel')
    : $t('system.user.passwordChange.require');
  Modal.confirm({
    title: withNote(label, record.username),
    content: cancel
      ? $t('system.user.passwordChange.cancelHint')
      : $t('system.user.passwordChange.requireHint'),
    async onOk() {
      await setUserPasswordChangeRequestApi([record.id], cancel ? 'cancel' : 'require');
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

function handleDataViewChange() {
  sorting.reset(true);
  listExport.value = undefined;
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

async function loadData() {
  if (!fieldsReady.value) return;
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      realName: applied.value.searchForm.realName || undefined,
      status: applied.value.searchForm.status,
      username: applied.value.searchForm.username || undefined,
    };
    const data = await getUserListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('user', listParams, data);
    searchableFields.value = data.searchableFields ?? [];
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
  apply,
  search: handleSearch,
} = useListQuery({
  filters: () => ({ searchForm, extraFilters }),
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

function resetSearchFilters() {
  resetListFilters(extraFilters);
  searchForm.username = '';
  searchForm.realName = '';
  searchForm.status = undefined;
}

async function handleReset() {
  sorting.reset();
  resetSearchFilters();
  if (route.query.userId === undefined) {
    await handleSearch();
  } else {
    const query = { ...route.query };
    delete query.userId;
    await router.replace({ query });
  }
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: UserApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: UserApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteUserArg0', { arg0: record.username }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteUserApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function handleStatusChange(record: UserApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setUserStatusApi([record.id], status);
    message.success($t('system.texts.operationSuccessful'));
    await loadData();
  } catch {
    // Restore the previous status.
  }
}

function handleResetPassword(record: UserApi.Item) {
  resetTarget.value = record;
  resetOpen.value = true;
}

function handleLock(record: UserApi.Item) {
  lockTarget.value = record;
  lockOpen.value = true;
}

function handleUnlock(record: UserApi.Item) {
  Modal.confirm({
    title: $t('system.texts.unlockAccount'),
    content: $t('system.texts.unlockAccountArg0', { arg0: record.username }),
    async onOk() {
      await unlockUserApi(record.id);
      message.success($t('system.texts.accountUnlocked'));
      await loadData();
    },
  });
}

// 恢复备份时被自动改名的账号：决定保留现在的账号名、已通知到本人后标记为已处理（改账号名也会清掉标记）。
function handleRestoreRenameHandled(record: UserApi.Item) {
  Modal.confirm({
    title: $t('system.user.restoreRename.confirmTitle'),
    content: $t('system.user.restoreRename.confirmContent', {
      from: record.restoreRenamedFrom,
      username: record.username,
    }),
    async onOk() {
      await markUserRestoreRenameHandledApi(record.id);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

// 弹窗只预览前几条失败原因，完整清单可下载。
const IMPORT_ERROR_PREVIEW = 10;

function handleDownloadTemplate() {
  downloadCsv('user-import-template.csv', userImportTemplate());
}

async function handleImport(file: File) {
  importing.value = true;
  try {
    const result = await importUsersApi(file);
    if (result.failed > 0) {
      Modal.confirm({
        cancelText: $t('system.texts.close'),
        content: result.errors.slice(0, IMPORT_ERROR_PREVIEW).join('\n'),
        okText: $t('system.texts.downloadErrorReport'),
        onOk: () => downloadCsv('user-import-errors.csv', importErrorReport(result.errors)),
        title: $t('system.texts.importCompleteArg0SucceededArg1Failed', {
          arg0: result.imported,
          arg1: result.failed,
        }),
      });
    } else {
      message.success($t('system.texts.successfullyImportedArg0Users', { arg0: result.imported }));
    }
    await loadData();
  } finally {
    importing.value = false;
  }
  return false;
}

function handleBatchSuccess() {
  clearBatchSelection();
  loadData();
}

function handleSuccess() {
  loadData();
}

let loadedRouteAccount: null | string | undefined = null;
function loadRouteAccount() {
  // Apply the target after field permissions load so hidden-filter cleanup cannot remove it.
  if (route.name !== 'UserManagement' || !fieldsReady.value) return;
  const userId = typeof route.query.userId === 'string' ? route.query.userId : undefined;
  if (loadedRouteAccount === userId) return;
  loadedRouteAccount = userId;
  resetSearchFilters();
  if (userId) extraFilters['filter.id'] = userId;
  apply();
  editOpen.value = false;
  void loadData();
}
watch(() => [route.name, route.query.userId, fieldsReady.value], loadRouteAccount);
onMounted(loadRouteAccount);

function flattenDepartments(
  items: DeptApi.Item[],
  prefix = '',
): { label: string; value: string }[] {
  return items.flatMap((item) => [
    { label: `${prefix}${item.name}`, value: item.id },
    ...flattenDepartments(item.children || [], `${prefix}${item.name} / `),
  ]);
}
async function loadSearchOptions() {
  const requests: Promise<void>[] = [];
  if (hasAccessByCodes(['system:dept:list']))
    requests.push(
      getDeptListApi().then((items) => {
        deptOptions.value = flattenDepartments(items);
      }),
    );
  if (hasAccessByCodes(['system:role:list']))
    requests.push(
      getRoleListApi({ page: 1, pageSize: 1000 }).then((data) => {
        roleOptions.value = data.items.map((item) => ({
          label: `${item.name} (${item.code})`,
          value: item.id,
        }));
      }),
    );
  if (hasAccessByCodes(['system:post:list']))
    requests.push(
      getPostListApi({ page: 1, pageSize: 1000 }).then((data) => {
        postOptions.value = data.items.map((item) => ({
          label: `${item.name} (${item.code})`,
          value: item.id,
        }));
      }),
    );
  await Promise.allSettled(requests);
}
onMounted(loadSearchOptions);
// 单行操作继续遵守当前账号和平台超管限制。
// 重置二次验证不可用时的提示：未开启，或按锁定规则不能操作这个账号。
function resetMfaHint(record: UserApi.Item) {
  if (!record.mfaEnabled) return $t('core.mfa.statusDisabled');
  return isManualLockDisabled(record, operationContext.value)
    ? $t('security.unavailable')
    : undefined;
}

function rowActions(record: UserApi.Item) {
  const resetReason = passwordBlockedReason(record, operationContext.value, true);
  const changeReason = passwordBlockedReason(record, operationContext.value);
  return [
    { key: 'detail', label: $t('system.texts.details'), run: () => showDetail(record) },
    {
      key: 'edit',
      label: $t('system.texts.edit'),
      access: 'system:user:edit',
      disabled: record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin.value,
      run: () => handleEdit(record),
    },

    {
      key: 'security',
      access: 'system:user:security',
      label: $t('security.title'),
      run: () => openSecurity(record),
    },
    {
      key: 'kick',
      access: 'monitor:online:kick',
      label: $t('security.kick'),
      disabled: Boolean(isManualLockDisabled(record, operationContext.value)),
      run: () => security.value?.confirm('kick', record),
    },
    {
      key: 'log',
      access: 'monitor:login-log:list',
      label: $t('system.texts.loginLogs'),
      run: () => router.push({ path: '/monitor/login-log', query: { account: record.username } }),
    },
    {
      key: 'resetPwd',
      access: 'system:user:resetPwd',
      label: $t('system.texts.resetPassword'),
      run: () => handleResetPassword(record),
      title: resetReason,
      disabled: Boolean(resetReason),
    },
    {
      key: 'forcePasswordChange',
      access: passwordChangePermission,
      label: record.passwordChangeRequested
        ? $t('system.user.passwordChange.cancel')
        : $t('system.user.passwordChange.require'),
      visible: record.passwordChangeRequested !== undefined && canView('passwordChangeRequested'),
      title: changeReason,
      disabled: Boolean(changeReason),
      run: () => handlePasswordChangeRequest(record),
    },
    {
      key: 'lock',
      access: 'system:user:lock',
      label: $t('system.texts.lock'),
      run: () => handleLock(record),
      visible: Boolean(!record.isLocked),
      disabled: Boolean(isManualLockDisabled(record, operationContext.value)),
    },
    {
      key: 'unlock',
      access: 'system:user:unlock',
      label: $t('system.texts.unlock'),
      run: () => handleUnlock(record),
      visible: Boolean(record.isLocked),
      disabled: Boolean(record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin.value),
    },
    {
      key: 'restoreRename',
      access: 'system:user:edit',
      label: $t('system.user.restoreRename.handled'),
      run: () => handleRestoreRenameHandled(record),
      visible: Boolean(record.restoreRenamedFrom),
      disabled: Boolean(record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin.value),
    },
    {
      // 沿用锁定规则，不能重置自己的二次验证，非平台超管不能重置平台超管的。本人可在个人中心关闭。
      key: 'resetMfa',
      access: 'system:user:resetMfa',
      label: $t('system.texts.resetMfa'),
      run: () => security.value?.confirm('reset-mfa', record),
      title: resetMfaHint(record),
      disabled: !record.mfaEnabled || Boolean(isManualLockDisabled(record, operationContext.value)),
    },
    {
      key: 'delete',
      access: 'system:user:delete',
      label: $t('system.texts.delete'),
      run: () => handleDelete(record),
      disabled: Boolean(isUserOperationLocked(record, operationContext.value)),
      danger: true,
    },
  ];
}
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('system.texts.userManagement')"
    resource="system:user"
    :fields="[
      { key: 'username', title: $t('system.texts.username') },
      { key: 'real_name', title: $t('system.texts.name') },
    ]"
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('system.texts.username')" data-field="username" data-field-query>
          <a-input
            v-model:value="searchForm.username"
            allow-clear
            :placeholder="$t('system.texts.enterAUsername')"
          />
        </a-form-item>
        <a-form-item
          v-if="searchableFields.includes('realName')"
          :label="$t('system.texts.name')"
          data-field="realName"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.realName"
            allow-clear
            :placeholder="$t('system.texts.enterAName')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.status')" data-field="status" data-field-query>
          <DictSelect
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('system.texts.select')"
            type="sys_common_status"
            value-type="number"
          />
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
      <a-button v-access:code="'system:user:import'" @click="handleDownloadTemplate">
        <template #icon><IconifyIcon icon="lucide:file-down" /> </template>
        {{ $t('system.texts.downloadImportTemplate') }}
      </a-button>
      <a-upload
        accept=".csv,text/csv"
        :before-upload="handleImport"
        :disabled="importing"
        :show-upload-list="false"
      >
        <a-button v-access:code="'system:user:import'" :loading="importing">
          <template #icon><IconifyIcon icon="lucide:upload" /> </template>
          {{ $t('system.texts.import') }}
        </a-button>
      </a-upload>

      <ListCreateButton v-access:code="'system:user:add'" @click="handleAdd">
        {{ $t('system.texts.addUser') }}
      </ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        :actions="passwordChangeActions"
        allow-delete
        allow-status
        delete-access-code="system:user:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="system:user:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
      <AccountSecurity
        ref="security"
        v-model:open="securityOpen"
        :record="securityRecord"
        :self-id="userStore.userInfo?.userId"
        :ids="batchSelectedIds"
        :busy="!!batchLoadingAction || loading"
        @success="handleBatchSuccess"
      />
      <UserBatchActions
        :dept-options="deptOptions"
        :role-options="roleOptions"
        :selected-ids="batchSelectedIds"
        @success="handleBatchSuccess"
      />
    </template>
    <a-tag v-if="extraFilters['filter.id']" class="mb-3" color="blue">
      {{ $t('listFilter.fields.id') }}: {{ extraFilters['filter.id'] }}
    </a-tag>
    <a-table
      :sorting="sorting"
      sort-resource="user"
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
        <template v-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'system:user:edit'"
            :checked="record.status === 1"
            :disabled="isUserOperationLocked(record, operationContext)"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>
        <template v-if="column.dataIndex === 'username'">
          <div class="flex min-w-0 items-center gap-2">
            <span class="min-w-0 truncate" :title="record.username">{{ record.username }}</span>
            <span
              v-if="record.isPlatformSuperAdmin || record.restoreRenamedFrom"
              class="flex max-w-[70%] shrink-0 gap-1"
            >
              <a-tag
                v-if="record.isPlatformSuperAdmin"
                class="!me-0 min-w-0 truncate"
                color="red"
                :title="$t('system.texts.platformSuperAdministrator')"
              >
                {{ $t('system.texts.platformSuperAdministrator') }}
              </a-tag>
              <a-tooltip
                v-if="record.restoreRenamedFrom"
                :title="
                  $t('system.user.restoreRename.tooltip', {
                    at: formatDateTime(record.restoreRenamedAt),
                    from: record.restoreRenamedFrom,
                  })
                "
              >
                <a-tag class="!me-0 min-w-0 truncate" color="orange" data-restore-renamed>
                  {{ $t('system.user.restoreRename.tag') }}
                </a-tag>
              </a-tooltip>
            </span>
          </div>
        </template>
        <template v-if="column.dataIndex === 'isLocked'">
          <a-tag v-if="record.isLocked" color="error">{{ $t('system.texts.locked') }}</a-tag>
          <span v-else>—</span>
        </template>
        <template v-if="column.dataIndex === 'lockedUntil'">
          {{ record.isLocked ? formatDateTime(record.lockedUntil) : '—' }}
        </template>
        <template v-if="column.dataIndex === 'validFrom'">
          {{ formatDateTime(record.validFrom) || $t('system.texts.unlimited') }}
        </template>
        <template v-if="column.dataIndex === 'validUntil'">
          {{ formatDateTime(record.validUntil) || $t('system.texts.permanent') }}
        </template>
        <template v-if="column.key === 'roleNames'">
          <TableCellTags :items="record.roleNames" empty-text="—" />
        </template>
        <template v-if="column.key === 'lastLoginAt'">
          {{ formatDateTime(record.lastLoginAt) || $t('system.texts.neverSignedIn') }}
        </template>
        <template v-if="column.key === 'postNames'">
          {{ joinList(record.postNames ?? []) || '—' }}
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="rowActions(record as UserApi.Item)"
        />
      </template>
    </a-table>

    <UserEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    <UserDetail v-model:open="detailOpen" :record="detailRecord" />

    <LockDialog v-model:open="lockOpen" :record="lockTarget" @success="loadData" />
    <ResetPasswordDialog v-model:open="resetOpen" :record="resetTarget" />
  </BusinessDataView>
</template>
