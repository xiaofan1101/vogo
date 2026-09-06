<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { IconifyIcon } from '@vben/icons';
import { useUserStore } from '@vben/stores';

import { message, Modal } from 'ant-design-vue';
import dayjs from 'dayjs';

import { createExportTaskApi } from '#/api/system/operations';
import {
  deleteUserApi,
  getUserListApi,
  importUsersApi,
  lockUserApi,
  resetUserPasswordApi,
  setUserStatusApi,
  unlockUserApi,
  type UserApi,
} from '#/api/system/user';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { createDatePickerPresets } from '#/utils/date-picker-presets';

import UserEdit from './edit.vue';

defineOptions({ name: 'UserManagement' });

const datePickerPresets = computed(() => createDatePickerPresets());
const userStore = useUserStore();
const router = useRouter();
const loading = ref(false);
const dataSource = ref<UserApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<undefined | UserApi.Item>();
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
  { dataIndex: 'username', title: $t('system.texts.username'), width: 120 },
  { dataIndex: 'realName', title: $t('system.texts.name'), width: 120 },
  { dataIndex: 'deptName', title: $t('system.texts.department'), width: 120 },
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
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<UserApi.Item>({
  deleteRequest: deleteUserApi,
  getCheckboxProps: (record) => ({
    disabled: isPlatformSuperAdminOperationDisabled(record),
  }),
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setUserStatusApi(ids, enabled ? 1 : 2),
});

function formatValidity(record: UserApi.Item) {
  if (!record.validFrom && !record.validUntil) {
    return $t('system.texts.permanent');
  }
  return $t('system.texts.arg0ToArg1', {
    arg0: record.validFrom || $t('system.texts.unlimited'),
    arg1: record.validUntil || $t('system.texts.unlimited'),
  });
}

function isPlatformSuperAdminOperationDisabled(record: UserApi.Item) {
  return (
    record.isLastPlatformSuperAdmin ||
    (record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin.value)
  );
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

async function loadData() {
  loading.value = true;
  try {
    const data = await getUserListApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      realName: searchForm.realName || undefined,
      status: searchForm.status,
      username: searchForm.username || undefined,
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
  searchForm.username = '';
  searchForm.realName = '';
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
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
    await resetUserPasswordApi(resetTarget.value.id, resetPassword.value);
    message.success($t('system.texts.passwordResetSuccessfully'));
    resetOpen.value = false;
  } finally {
    resetting.value = false;
  }
}

function handleLock(record: UserApi.Item) {
  lockTarget.value = record;
  lockUntil.value = dayjs().add(30, 'minute').format('YYYY-MM-DD HH:mm:ss');
  lockOpen.value = true;
}

async function handleLockSubmit() {
  if (!lockTarget.value || !lockUntil.value || !dayjs(lockUntil.value).isAfter(dayjs())) {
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

async function handleExport() {
  exporting.value = true;
  try {
    await createExportTaskApi('user', {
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

async function handleImport(file: File) {
  importing.value = true;
  try {
    const result = await importUsersApi(file);
    if (result.failed > 0) {
      Modal.warning({
        content: result.errors.join('\n'),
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

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <BusinessDataView
    resource="system:user"
    :fields="[
      { key: 'username', title: $t('system.texts.username') },
      { key: 'real_name', title: $t('system.texts.name') },
    ]"
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <div class="p-4">
      <a-card class="mb-4">
        <a-form layout="inline">
          <a-form-item :label="$t('system.texts.username')">
            <a-input
              v-model:value="searchForm.username"
              allow-clear
              :placeholder="$t('system.texts.enterAUsername')"
            />
          </a-form-item>
          <a-form-item :label="$t('system.texts.name')">
            <a-input
              v-model:value="searchForm.realName"
              allow-clear
              :placeholder="$t('system.texts.enterAName')"
            />
          </a-form-item>
          <a-form-item :label="$t('system.texts.status')">
            <a-select
              v-model:value="searchForm.status"
              :style="{ width: '120px' }"
              allow-clear
              :placeholder="$t('system.texts.select')"
            >
              <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
              <a-select-option :value="2">{{ $t('system.texts.disabled') }}</a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item>
            <a-button type="primary" @click="handleSearch">
{{
              $t('system.texts.search2')
            }}
</a-button>
            <a-button class="ml-2" @click="handleReset">{{ $t('system.texts.reset') }}</a-button>
          </a-form-item>
        </a-form>
      </a-card>

      <a-card>
        <div class="mb-4 flex items-center justify-between">
          <span class="text-lg font-medium">{{ $t('system.texts.userManagement') }}</span>
          <div class="flex items-center gap-2">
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
            <a-button
              v-access:code="'system:export:create'"
              :loading="exporting"
              @click="handleExport"
            >
              <template #icon><IconifyIcon icon="lucide:download" /></template>
              {{ $t('system.texts.export') }}
            </a-button>
            <a-button v-access:code="'system:user:add'" type="primary" @click="handleAdd">
              <template #icon><IconifyIcon icon="lucide:plus" /></template>
              {{ $t('system.texts.addUser') }}
            </a-button>
          </div>
        </div>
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
                :disabled="isPlatformSuperAdminOperationDisabled(record)"
                :request="(checked: boolean) => handleStatusChange(record, checked)"
              />
            </template>
            <template v-if="column.dataIndex === 'username'">
              <a-space>
                <span>{{ record.username }}</span>
                <a-tag v-if="record.isPlatformSuperAdmin" color="red">
                  {{ $t('system.texts.platformSuperAdministrator') }}
                </a-tag>
              </a-space>
            </template>
            <template v-if="column.dataIndex === 'lockedUntil'">
              <a-space v-if="record.isLocked" direction="vertical" :size="0">
                <a-tag color="error">{{ $t('system.texts.locked') }}</a-tag>
                <span class="text-xs text-gray-500">
                  {{ record.lockedUntil }}
                </span>
              </a-space>
              <span v-else>—</span>
            </template>
            <template v-if="column.key === 'validity'">
              <span>{{ formatValidity(record) }}</span>
            </template>
            <template v-if="column.key === 'action'">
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
                :disabled="record.isPlatformSuperAdmin && !currentIsPlatformSuperAdmin"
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
                v-access:code="'system:user:delete'"
                :disabled="isPlatformSuperAdminOperationDisabled(record)"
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
      </a-card>

      <UserEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />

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
              value-format="YYYY-MM-DD HH:mm:ss"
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
    </div>
  </BusinessDataView>
</template>
