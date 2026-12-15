<script lang="ts" setup>
import type { DeptApi } from '#/api/system/dept';
import type { UserApi } from '#/api/system/user';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';
import { useUserStore } from '@vben/stores';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import { getDeptListApi } from '#/api/system/dept';
import { createExportTaskApi } from '#/api/system/operations';
import { getPostListApi } from '#/api/system/post';
import { getRoleListApi } from '#/api/system/role';
import {
  deleteUserApi,
  getUserListApi,
  importUsersApi,
  lockUserApi,
  markUserRestoreRenameHandledApi,
  resetUserPasswordApi,
  setUserStatusApi,
  unlockUserApi,
} from '#/api/system/user';
import { resetUserMfaApi } from '#/api/system/user-mfa';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { downloadCsv } from '#/utils/csv';
import { createDatePickerPresets } from '#/utils/date-picker-presets';
import { interfaceNow, parseInterfaceTime } from '#/utils/interface-time';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';
import { joinList } from '#/utils/list-text';

import UserBatchActions from './batch-actions.vue';
import UserDetail from './detail.vue';
import UserEdit from './edit.vue';
import { importErrorReport, userImportTemplate } from './import-template';
import { isUserOperationLocked } from './user-operations';

defineOptions({ name: 'UserManagement' });
const { hasAccessByCodes } = useAccess();
// 导出任务要求同时具备创建导出任务和导出用户两个权限，与服务端校验一致。
const canExportUsers = computed(
  () => hasAccessByCodes(['system:export:create']) && hasAccessByCodes(['system:user:export']),
);
const { ready: fieldsReady } = useFieldAccess('system:user');
const deptOptions = ref<{ label: string; value: string }[]>([]);
const postOptions = ref<{ label: string; value: string }[]>([]);
const roleOptions = ref<{ label: string; value: string }[]>([]);
const searchableFields = ref<string[]>([]);
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('user', extraFilterFields.value, searchableFields.value).map(
    (field): ListFilterField => {
      if (field.key === 'filter.postId' && hasAccessByCodes(['system:post:list']))
        return {
          ...field,
          kind: 'select',
          label: $t('system.texts.post'),
          options: postOptions.value,
        };
      if (field.key === 'filter.deptScopeId' && hasAccessByCodes(['system:dept:list']))
        return { ...field, kind: 'select', options: deptOptions.value };
      return field;
    },
  ),
);
const extraFilterFields = computed<ListFilterField[]>(
  () =>
    [
      {
        key: 'deptId',
        label: $t('listFilter.department'),
        kind: 'select',
        options: deptOptions.value,
      },
      { key: 'roleId', label: $t('listFilter.role'), kind: 'select', options: roleOptions.value },
      { key: 'phone', label: $t('listFilter.phone') },
      { key: 'email', label: $t('listFilter.email') },
      {
        key: 'lockedState',
        label: $t('listFilter.lockedState'),
        kind: 'select',
        options: [
          { label: $t('listFilter.locked'), value: 'locked' },
          { label: $t('listFilter.unlocked'), value: 'unlocked' },
        ],
      },
      {
        key: 'createdFrom',
        toKey: 'createdTo',
        label: $t('listFilter.createdRange'),
        kind: 'date-range',
      },
    ].filter((field) => {
      if (['email', 'phone'].includes(field.key)) return searchableFields.value.includes(field.key);
      if (field.key === 'deptId') return hasAccessByCodes(['system:dept:list']);
      if (field.key === 'roleId') return hasAccessByCodes(['system:role:list']);
      return true;
    }) as ListFilterField[],
);

const datePickerPresets = computed(() => createDatePickerPresets());
const userStore = useUserStore();
const router = useRouter();
const route = useRoute();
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
const exporting = ref(false);
const importing = ref(false);
const resetOpen = ref(false);
const resetting = ref(false);
const resetPassword = ref('');
const resetTarget = ref<UserApi.Item>();
const lockOpen = ref(false);
const locking = ref(false);
const lockTarget = ref<UserApi.Item>();
const lockUntil = ref('');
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
  { dataIndex: 'username', ellipsis: true, title: $t('system.texts.username'), width: 120 },
  { dataIndex: 'realName', ellipsis: true, title: $t('system.texts.name'), width: 120 },
  {
    dataIndex: 'deptName',
    ellipsis: true,
    title: $t('identity.employees.accountDepartment'),
    width: 120,
  },
  { key: 'roleNames', title: $t('system.texts.role'), width: 200 },
  { key: 'postNames', title: $t('system.texts.post'), width: 140 },
  { dataIndex: 'email', ellipsis: true, title: $t('system.texts.email'), width: 180 },
  { key: 'lastLoginAt', title: $t('system.texts.lastLoginAt'), width: 170 },
  { dataIndex: 'phone', title: $t('system.texts.mobileNumber'), width: 140 },
  { dataIndex: 'lockedUntil', title: $t('system.texts.accountLock'), width: 180 },
  { ellipsis: true, key: 'validity', title: $t('system.texts.accountValidity'), width: 220 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 100 },
  { dataIndex: 'sort', title: $t('system.texts.sortOrder'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 260 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedIds: batchSelectedIds,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<UserApi.Item>({
  deleteRequest: deleteUserApi,
  getCheckboxProps: (record) => ({
    disabled: isUserOperationLocked(record, operationContext.value),
  }),
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setUserStatusApi(ids, enabled ? 1 : 2),
});

function formatValidity(record: UserApi.Item) {
  if (!record.validFrom && !record.validUntil) {
    return $t('system.texts.permanent');
  }
  return $t('system.texts.arg0ToArg1', {
    arg0: formatDateTime(record.validFrom) || $t('system.texts.unlimited'),
    arg1: formatDateTime(record.validUntil) || $t('system.texts.unlimited'),
  });
}

function isManualLockDisabled(record: UserApi.Item) {
  return (
    record.id === userStore.userInfo?.userId ||
    (record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin.value)
  );
}

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

let listRequest = 0;
async function loadData() {
  if (!fieldsReady.value) return;
  const request = ++listRequest;
  loading.value = true;
  try {
    const data = await getUserListApi({
      ...buildListFilterParams(extraFilters),
      page: pagination.current,
      pageSize: pagination.pageSize,
      realName: searchForm.realName || undefined,
      status: searchForm.status,
      username: searchForm.username || undefined,
    });
    if (request !== listRequest) return;
    searchableFields.value = data.searchableFields ?? [];
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    if (request === listRequest) loading.value = false;
  }
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleSearch() {
  clearBatchSelection();
  pagination.current = 1;
  loadData();
}

function resetSearchFilters() {
  clearBatchSelection();
  resetListFilters(extraFilters);
  searchForm.username = '';
  searchForm.realName = '';
  searchForm.status = undefined;
  pagination.current = 1;
}

async function handleReset() {
  resetSearchFilters();
  if (route.query.userId === undefined) {
    await loadData();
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
  resetPassword.value = '';
  resetOpen.value = true;
}

async function handleResetPasswordSubmit() {
  if (!resetTarget.value || !resetPassword.value) {
    message.warning($t('system.texts.enterANewPassword'));
    return;
  }
  resetting.value = true;
  try {
    await resetUserPasswordApi([resetTarget.value.id], resetPassword.value);
    message.success($t('system.texts.passwordResetSuccessfully'));
    resetOpen.value = false;
  } finally {
    resetting.value = false;
  }
}

function handleLock(record: UserApi.Item) {
  lockTarget.value = record;
  // 带时区偏移发送，后端按偏移换算，不受服务器时区影响。
  lockUntil.value = interfaceNow().add(30, 'minute').format('YYYY-MM-DDTHH:mm:ssZ');
  lockOpen.value = true;
}

async function handleLockSubmit() {
  if (
    !lockTarget.value ||
    !lockUntil.value ||
    !parseInterfaceTime(lockUntil.value).isAfter(interfaceNow())
  ) {
    message.warning($t('system.texts.lockUntilMustBeFuture'));
    return;
  }
  locking.value = true;
  try {
    await lockUserApi(lockTarget.value.id, lockUntil.value);
    message.success($t('system.texts.accountLocked'));
    lockOpen.value = false;
    await loadData();
  } finally {
    locking.value = false;
  }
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

function handleResetMfa(record: UserApi.Item) {
  Modal.confirm({
    title: $t('system.texts.resetMfa'),
    content: $t('system.texts.resetMfaConfirm', { arg0: record.username }),
    async onOk() {
      await resetUserMfaApi(record.id);
      message.success($t('system.texts.mfaReset'));
      await loadData();
    },
  });
}

async function handleExport() {
  exporting.value = true;
  try {
    await createExportTaskApi('user', {
      ...buildListFilterParams(extraFilters),
      realName: searchForm.realName || undefined,
      status: searchForm.status,
      username: searchForm.username || undefined,
    });
    message.success($t('operations.export.created'));
    await router.push('/system/export-task');
  } finally {
    exporting.value = false;
  }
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
</script>

<template>
  <BusinessDataView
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
          <a-button type="primary" @click="handleSearch">
            {{ $t('system.texts.search2') }}
          </a-button>
          <a-button class="ms-2" @click="handleReset">{{ $t('system.texts.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <TableBatchActions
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
      <UserBatchActions
        :dept-options="deptOptions"
        :role-options="roleOptions"
        :selected-ids="batchSelectedIds"
        @success="handleBatchSuccess"
      />
      <div class="flex items-center gap-2">
        <a-button v-access:code="'system:user:import'" @click="handleDownloadTemplate">
          <template #icon><IconifyIcon icon="lucide:file-down" /></template>
          {{ $t('system.texts.downloadImportTemplate') }}
        </a-button>
        <a-upload
          accept=".csv,text/csv"
          :before-upload="handleImport"
          :disabled="importing"
          :show-upload-list="false"
        >
          <a-button v-access:code="'system:user:import'" :loading="importing">
            <template #icon><IconifyIcon icon="lucide:upload" /></template>
            {{ $t('system.texts.import') }}
          </a-button>
        </a-upload>
        <a-button v-if="canExportUsers" :loading="exporting" @click="handleExport">
          <template #icon><IconifyIcon icon="lucide:download" /></template>
          {{ $t('operations.common.exportAll') }}
        </a-button>
        <a-button v-access:code="'system:user:add'" type="primary" @click="handleAdd">
          <template #icon><IconifyIcon icon="lucide:plus" /></template>
          {{ $t('system.texts.addUser') }}
        </a-button>
      </div>
    </template>
    <a-tag v-if="extraFilters['filter.id']" class="mb-3" color="blue">
      {{ $t('listFilter.fields.id') }}: {{ extraFilters['filter.id'] }}
    </a-tag>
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
        showTotal: (total: number) => $t('system.texts.arg0Items', { arg0: total }),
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
            <a-tag v-if="record.isPlatformSuperAdmin" class="shrink-0" color="red">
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
              <a-tag class="shrink-0" color="orange" data-restore-renamed>
                {{ $t('system.user.restoreRename.tag') }}
              </a-tag>
            </a-tooltip>
          </div>
        </template>
        <template v-if="column.dataIndex === 'lockedUntil'">
          <a-space v-if="record.isLocked" direction="vertical" :size="0">
            <a-tag color="error">{{ $t('system.texts.locked') }}</a-tag>
            <span class="text-xs text-gray-500">
              {{ formatDateTime(record.lockedUntil) }}
            </span>
          </a-space>
          <span v-else>—</span>
        </template>
        <template v-if="column.key === 'validity'">
          <span>{{ formatValidity(record) }}</span>
        </template>
        <template v-if="column.key === 'roleNames'">
          <a-tag v-for="name in record.roleNames ?? []" :key="name">{{ name }}</a-tag>
          <span v-if="!record.roleNames?.length">—</span>
        </template>
        <template v-if="column.key === 'lastLoginAt'">
          {{ formatDateTime(record.lastLoginAt) || $t('system.texts.neverSignedIn') }}
        </template>
        <template v-if="column.key === 'postNames'">
          {{ joinList(record.postNames ?? []) || '—' }}
        </template>
        <template v-if="column.key === 'action'">
          <a-button size="small" type="link" @click="showDetail(record)">
            {{ $t('system.texts.details') }}
          </a-button>
          <a-button
            v-access:code="'system:user:edit'"
            :disabled="record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin"
            size="small"
            type="link"
            @click="handleEdit(record)"
          >
            {{ $t('system.texts.edit') }}
          </a-button>
          <a-button
            v-access:code="'system:user:resetPwd'"
            :disabled="
              (record.identitySourceId && record.identitySourceId !== '0') ||
              (record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin)
            "
            size="small"
            type="link"
            @click="handleResetPassword(record)"
          >
            {{ $t('system.texts.resetPassword') }}
          </a-button>
          <a-button
            v-if="!record.isLocked"
            v-access:code="'system:user:lock'"
            :disabled="isManualLockDisabled(record)"
            size="small"
            type="link"
            @click="handleLock(record)"
          >
            {{ $t('system.texts.lock') }}
          </a-button>
          <a-button
            v-if="record.isLocked"
            v-access:code="'system:user:unlock'"
            :disabled="record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin"
            size="small"
            type="link"
            @click="handleUnlock(record)"
          >
            {{ $t('system.texts.unlock') }}
          </a-button>
          <a-button
            v-if="record.restoreRenamedFrom"
            v-access:code="'system:user:edit'"
            :disabled="record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin"
            size="small"
            type="link"
            @click="handleRestoreRenameHandled(record)"
          >
            {{ $t('system.user.restoreRename.handled') }}
          </a-button>
          <!-- 与锁定相同：不能重置自己的，非平台超管不能重置平台超管的；自己的二次验证在个人中心关闭。 -->
          <a-button
            v-if="record.mfaEnabled"
            v-access:code="'system:user:resetMfa'"
            :disabled="isManualLockDisabled(record)"
            size="small"
            type="link"
            @click="handleResetMfa(record)"
          >
            {{ $t('system.texts.resetMfa') }}
          </a-button>
          <a-button
            v-access:code="'system:user:delete'"
            :disabled="isUserOperationLocked(record, operationContext)"
            danger
            size="small"
            type="link"
            @click="handleDelete(record)"
          >
            {{ $t('system.texts.delete') }}
          </a-button>
        </template>
      </template>
    </a-table>

    <UserEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    <UserDetail v-model:open="detailOpen" :record="detailRecord" />

    <a-modal
      v-model:open="lockOpen"
      :confirm-loading="locking"
      :title="$t('system.texts.lockAccountArg0', { arg0: lockTarget?.username || '' })"
      @ok="handleLockSubmit"
    >
      <a-form layout="vertical">
        <a-form-item :label="$t('system.texts.lockUntil')" required>
          <a-date-picker
            v-model:value="lockUntil"
            :presets="datePickerPresets"
            class="w-full"
            show-time
            value-format="YYYY-MM-DDTHH:mm:ssZ"
          />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      v-model:open="resetOpen"
      :confirm-loading="resetting"
      :title="$t('system.texts.resetPassword')"
      @ok="handleResetPasswordSubmit"
    >
      <a-form layout="vertical">
        <a-form-item :label="$t('system.texts.userArg0', { arg0: resetTarget?.username || '' })">
          <a-input-password
            v-model:value="resetPassword"
            autocomplete="new-password"
            :placeholder="$t('system.texts.enterANewPasswordThatMeetsTheCurrentSecurityPolicy')"
          />
        </a-form-item>
      </a-form>
    </a-modal>
  </BusinessDataView>
</template>
