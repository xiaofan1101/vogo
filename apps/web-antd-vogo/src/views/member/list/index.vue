<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { VCropper } from '@vben/common-ui';
import { IconifyIcon } from '@vben/icons';
import { useUserStore } from '@vben/stores';

import { message, Modal } from 'ant-design-vue';

import {
  adjustMemberBalanceApi,
  adjustMemberPointsApi,
  deleteMemberApi,
  editMemberApi,
  getMemberGroupListApi,
  getMemberLevelListApi,
  getMemberListApi,
  importMembersApi,
  type MemberApi,
  resetMemberPasswordApi,
  setMembersGroupApi,
  setMemberStatusApi,
  uploadMemberAvatarApi,
} from '#/api/member/member';
import { createExportTaskApi } from '#/api/system/operations';
import BusinessDataView from '#/components/business-data-view.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { createDatePickerPresets } from '#/utils/date-picker-presets';
import {
  buildListFilterParams,
  type ListFilterField,
  type ListFilterValues,
  resetListFilters,
} from '#/utils/list-filters';

import { createPointsRequests } from './points-request';

defineOptions({ name: 'TenantMemberList' });
const searchableFields = ref<string[]>([]);
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('member', extraFilterFields.value, searchableFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  {
    key: 'levelId',
    label: $t('listFilter.level'),
    kind: 'select',
    options: levelList.value.map((item) => ({ label: item.name, value: item.id })),
  },
]);

const datePickerPresets = computed(() => createDatePickerPresets());
const router = useRouter();

const loading = ref(false);
const saving = ref(false);
const dataSource = ref<MemberApi.MemberItem[]>([]);
const editOpen = ref(false);
const exporting = ref(false);
const importing = ref(false);
const avatarCropOpen = ref(false);
const avatarCropSource = ref('');
const avatarCropperRef = ref<InstanceType<typeof VCropper> | null>(null);
const avatarCropping = ref(false);
const avatarPreviewUrl = ref('');
const avatarPreviewObjectUrl = ref('');
const pendingAvatarFile = ref<File>();
const levelList = ref<MemberApi.LevelItem[]>([]);
const groupList = ref<MemberApi.GroupItem[]>([]);
const groupOpen = ref(false);
const groupSaving = ref(false);
const selectedGroupId = ref<string>();
const balanceOpen = ref(false);
const balanceSaving = ref(false);
const balanceTarget = ref<MemberApi.MemberItem>();
const balanceForm = reactive({ amount: undefined as number | undefined, bizNo: '', reason: '' });
const pointsRequests = createPointsRequests(sessionStorage);
const pointsUser = useUserStore();
const pointsAdjusting = ref(false);
const pointsOpen = ref(false);
const pointsTarget = ref<MemberApi.MemberItem>();
const resetOpen = ref(false);
const resetting = ref(false);
const resetPassword = ref('');
const resetTarget = ref<MemberApi.MemberItem>();
const selectedMember = ref<MemberApi.MemberItem>();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({
  groupId: undefined as string | undefined,
  keyword: '',
  status: undefined as number | undefined,
});
const pointsForm = reactive({
  points: undefined as number | undefined,
  reason: '',
});
const form = reactive<MemberApi.MemberEditParams>({
  username: '',
  status: 1,
});

const columns = computed(() => [
  { key: 'memberInfo', title: $t('member.list.memberInfo'), width: 250 },
  { key: 'contactInfo', title: $t('member.list.contactInfo'), width: 220 },
  { dataIndex: 'levelName', title: $t('member.list.level'), width: 120 },
  { dataIndex: 'groupName', title: $t('operations.member.groupName'), width: 120 },
  { dataIndex: 'points', title: $t('member.list.points'), width: 100 },
  { dataIndex: 'balance', title: $t('operations.member.balance'), width: 120 },
  { dataIndex: 'lastLoginAt', title: $t('member.list.lastLogin'), width: 180 },
  { dataIndex: 'status', title: $t('member.common.status'), width: 100 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('member.common.actions'), width: 340 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedIds,
  selectedRowKeys,
} = useTableBatchSelection<MemberApi.MemberItem>({
  deleteRequest: deleteMemberApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setMemberStatusApi(ids, enabled ? 1 : 2),
});

async function loadData() {
  loading.value = true;
  try {
    const data = await getMemberListApi({
      ...buildListFilterParams(extraFilters),
      keyword: searchForm.keyword || undefined,
      groupId: searchForm.groupId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
    });
    dataSource.value = data.items;
    searchableFields.value = data.searchableFields ?? [];
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

async function loadLevelOptions() {
  const data = await getMemberLevelListApi({ page: 1, pageSize: 100, status: -1 });
  levelList.value = data.items;
}

async function loadGroupOptions() {
  const data = await getMemberGroupListApi({ page: 1, pageSize: 100, status: 1 });
  groupList.value = data.items;
}

function clearAvatarCropSource() {
  if (avatarCropSource.value) {
    URL.revokeObjectURL(avatarCropSource.value);
    avatarCropSource.value = '';
  }
}

function clearPendingAvatarFile() {
  pendingAvatarFile.value = undefined;
  if (avatarPreviewObjectUrl.value) {
    URL.revokeObjectURL(avatarPreviewObjectUrl.value);
    avatarPreviewObjectUrl.value = '';
  }
}

function resetForm() {
  clearPendingAvatarFile();
  clearAvatarCropSource();
  avatarPreviewUrl.value = '';
  Object.assign(form, {
    avatarAttachmentId: undefined,
    birthday: undefined,
    email: '',
    gender: 0,
    groupId: undefined,
    id: undefined,
    levelId: undefined,
    nickname: '',
    password: '',
    phone: '',
    realName: '',
    remark: '',
    status: 1,
    username: '',
  });
}

function handleAdd() {
  resetForm();
  selectedMember.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: MemberApi.MemberItem) {
  resetForm();
  selectedMember.value = record;
  Object.assign(form, {
    avatarAttachmentId: record.avatarAttachmentId === '0' ? undefined : record.avatarAttachmentId,
    birthday: record.birthday || undefined,
    email: record.email,
    gender: record.gender,
    groupId: record.groupId === '0' ? undefined : record.groupId,
    id: record.id,
    levelId: record.levelId === '0' ? undefined : record.levelId,
    nickname: record.nickname,
    password: '',
    phone: record.phone,
    realName: record.realName,
    remark: record.remark,
    status: record.status,
    username: record.username,
  });
  avatarPreviewUrl.value = record.avatarUrl;
  editOpen.value = true;
}

function handleEditCancel() {
  editOpen.value = false;
  resetForm();
  selectedMember.value = undefined;
}

function handleAvatarSelect(file: File) {
  const supported = /\.(?:jpe?g|png|webp)$/i.test(file.name);
  if (!supported) {
    message.warning($t('member.list.avatarTypeInvalid'));
    return false;
  }
  if (file.size > 2 * 1024 * 1024) {
    message.warning($t('member.list.avatarSizeInvalid'));
    return false;
  }
  clearAvatarCropSource();
  avatarCropSource.value = URL.createObjectURL(file);
  avatarCropOpen.value = true;
  return false;
}

function handleAvatarCropCancel() {
  avatarCropOpen.value = false;
  clearAvatarCropSource();
}

async function handleAvatarCropConfirm() {
  const cropper = avatarCropperRef.value;
  if (!cropper) return;
  avatarCropping.value = true;
  try {
    const cropped = await cropper.getCropImage('image/png', 0.92, 'blob', 512, 512);
    if (!(cropped instanceof Blob) || cropped.size === 0) {
      message.error($t('member.list.avatarCropFailed'));
      return;
    }
    clearPendingAvatarFile();
    const file = new File([cropped], `member-avatar-${Date.now()}.png`, {
      type: 'image/png',
    });
    pendingAvatarFile.value = file;
    avatarPreviewObjectUrl.value = URL.createObjectURL(file);
    avatarPreviewUrl.value = avatarPreviewObjectUrl.value;
    form.avatarAttachmentId = undefined;
    avatarCropOpen.value = false;
    clearAvatarCropSource();
  } catch {
    message.error($t('member.list.avatarCropFailed'));
  } finally {
    avatarCropping.value = false;
  }
}

function handleAvatarRemove() {
  clearPendingAvatarFile();
  avatarPreviewUrl.value = '';
  form.avatarAttachmentId = undefined;
}

async function handleSave() {
  if (!form.username.trim()) {
    message.warning($t('member.list.validateAccount'));
    return;
  }
  if (!form.id && !form.password) {
    message.warning($t('member.list.validateInitialPassword'));
    return;
  }
  saving.value = true;
  try {
    if (pendingAvatarFile.value) {
      const uploaded = await uploadMemberAvatarApi(pendingAvatarFile.value);
      form.avatarAttachmentId = uploaded.attachmentId;
      clearPendingAvatarFile();
      avatarPreviewUrl.value = uploaded.url;
    }
    await editMemberApi(form);
    message.success($t('member.common.operationSuccess'));
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function handleDelete(record: MemberApi.MemberItem) {
  Modal.confirm({
    content: $t('member.list.deleteConfirm', { name: record.username }),
    title: $t('member.list.confirmDelete'),
    async onOk() {
      await deleteMemberApi([record.id]);
      message.success($t('member.common.operationSuccess'));
      await loadData();
    },
  });
}

async function handleStatus(record: MemberApi.MemberItem, checked: boolean) {
  await setMemberStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('member.common.operationSuccess'));
}

function handleResetPassword(record: MemberApi.MemberItem) {
  resetTarget.value = record;
  resetPassword.value = '';
  resetOpen.value = true;
}

async function handleResetPasswordSubmit() {
  if (!resetTarget.value || !resetPassword.value) {
    message.warning($t('member.list.validateNewPassword'));
    return;
  }
  resetting.value = true;
  try {
    await resetMemberPasswordApi(resetTarget.value.id, resetPassword.value);
    message.success($t('member.list.passwordResetSuccess'));
    resetOpen.value = false;
  } finally {
    resetting.value = false;
  }
}

async function handleExport() {
  exporting.value = true;
  try {
    await createExportTaskApi('member', {
      ...buildListFilterParams(extraFilters),
      groupId: searchForm.groupId,
      keyword: searchForm.keyword || undefined,
      status: searchForm.status,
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
    const result = await importMembersApi(file);
    if (result.failed > 0) {
      Modal.warning({
        content: result.errors.join('\n'),
        title: $t('member.list.importComplete', {
          failed: result.failed,
          success: result.imported,
        }),
      });
    } else {
      message.success($t('member.list.importSuccess', { count: result.imported }));
    }
    await loadData();
  } finally {
    importing.value = false;
  }
  return false;
}

function handleAdjustPoints(record: MemberApi.MemberItem) {
  pointsTarget.value = record;
  pointsForm.points = undefined;
  pointsForm.reason = '';
  pointsOpen.value = true;
}

async function handleAdjustPointsSubmit() {
  if (pointsAdjusting.value) return;
  if (
    !pointsTarget.value ||
    !Number.isSafeInteger(pointsForm.points) ||
    !pointsForm.points ||
    pointsForm.points < 1
  ) {
    message.warning($t('member.list.validatePoints'));
    return;
  }
  const reason = pointsForm.reason.trim();
  if (!reason) {
    message.warning($t('member.list.validateReason'));
    return;
  }
  pointsAdjusting.value = true;
  try {
    const intent = { memberId: pointsTarget.value.id, points: pointsForm.points, reason };
    const scope = JSON.stringify([pointsUser.userInfo?.tenantId, pointsUser.userInfo?.userId]);
    const requestId = await pointsRequests.prepare(scope, intent);
    await adjustMemberPointsApi(intent.memberId, intent.points, intent.reason, requestId);
    await pointsRequests.complete(scope, intent);
    message.success($t('member.list.pointsIncreaseSuccess'));
    pointsOpen.value = false;
    await loadData();
  } finally {
    pointsAdjusting.value = false;
  }
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleBulkGroup() {
  selectedGroupId.value = undefined;
  groupOpen.value = true;
}

async function handleBulkGroupSubmit() {
  groupSaving.value = true;
  try {
    await setMembersGroupApi(selectedIds.value, selectedGroupId.value);
    message.success($t('operations.common.operationSuccess'));
    groupOpen.value = false;
    clearBatchSelection();
    await loadData();
  } finally {
    groupSaving.value = false;
  }
}

function handleAdjustBalance(record: MemberApi.MemberItem) {
  balanceTarget.value = record;
  Object.assign(balanceForm, { amount: undefined, bizNo: '', reason: '' });
  balanceOpen.value = true;
}

async function handleAdjustBalanceSubmit() {
  if (
    !balanceTarget.value ||
    !balanceForm.amount ||
    !balanceForm.bizNo.trim() ||
    !balanceForm.reason.trim()
  ) {
    message.warning($t('operations.common.completeRequired'));
    return;
  }
  balanceSaving.value = true;
  try {
    await adjustMemberBalanceApi(
      balanceTarget.value.id,
      balanceForm.amount,
      balanceForm.bizNo.trim(),
      balanceForm.reason.trim(),
    );
    message.success($t('operations.common.operationSuccess'));
    balanceOpen.value = false;
    await loadData();
  } finally {
    balanceSaving.value = false;
  }
}

onMounted(() => Promise.all([loadData(), loadLevelOptions(), loadGroupOptions()]));
onBeforeUnmount(() => {
  clearPendingAvatarFile();
  clearAvatarCropSource();
});

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}
const initialListSearch = { ...searchForm };
function handleListSearch() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}
function handleListReset() {
  resetListFilters(extraFilters);
  Object.assign(searchForm, initialListSearch);
  handleListSearch();
}

useFieldAccess('member:tenant-member');
</script>

<template>
  <BusinessDataView
    :title="$t('member.list.title')"
    resource="member:tenant-member"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleListSearch">
        <a-form-item :label="$t('member.list.keyword')" data-field="keyword" data-field-query>
          <a-input
            v-model:value="searchForm.keyword"
            allow-clear
            :placeholder="$t('member.list.keywordPlaceholder')"
          />
        </a-form-item>
        <a-form-item :label="$t('member.common.status')" data-field="status" data-field-query>
          <a-select
            v-model:value="searchForm.status"
            allow-clear
            :placeholder="$t('member.common.select')"
            style="width: 120px"
          >
            <a-select-option :value="1">{{ $t('member.common.enabled') }}</a-select-option>
            <a-select-option :value="2">{{ $t('member.common.disabled') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item
          :label="$t('operations.member.groupName')"
          data-field="groupId"
          data-field-query
        >
          <a-select
            v-model:value="searchForm.groupId"
            allow-clear
            :placeholder="$t('operations.member.selectGroup')"
            style="width: 160px"
          >
            <a-select-option v-for="group in groupList" :key="group.id" :value="group.id">
              {{ group.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <ListMoreFilters
            v-model="extraFilters"
            :fields="completeFilterFields"
            @search="handleListSearch"
          />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleListSearch">
            {{ $t('member.common.search') }}
          </a-button>
          <a-button class="ml-2" @click="handleListReset">{{ $t('member.common.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="member:tenant-member:delete"
        :loading-action="batchLoadingAction"
        :selected-count="selectedRowKeys.length"
        status-access-code="member:tenant-member:status"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
      <div class="flex items-center gap-2">
        <a-button
          v-access:code="'member:group:edit'"
          :disabled="selectedRowKeys.length === 0"
          @click="handleBulkGroup"
        >
          {{ $t('operations.member.bulkSetGroup') }}
        </a-button>
        <a-upload
          accept=".csv,text/csv"
          :before-upload="handleImport"
          :disabled="importing"
          :show-upload-list="false"
        >
          <a-button v-access:code="'member:tenant-member:import'" :loading="importing">
            <template #icon><IconifyIcon icon="lucide:upload" /></template>
            {{ $t('member.list.import') }}
          </a-button>
        </a-upload>
        <a-button v-access:code="'system:export:create'" :loading="exporting" @click="handleExport">
          <template #icon><IconifyIcon icon="lucide:download" /></template>
          {{ $t('member.list.export') }}
        </a-button>
        <a-button v-access:code="'member:tenant-member:add'" type="primary" @click="handleAdd">
          <template #icon><IconifyIcon icon="lucide:plus" /></template>
          {{ $t('member.list.add') }}
        </a-button>
      </div>
    </template>
    <div class="px-5 pb-5">
      <a-table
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
        :scroll="{ x: 'max-content' }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'memberInfo'">
            <div class="font-medium">{{ record.username }}</div>
            <div class="text-xs text-gray-500">
              {{ [record.nickname, record.realName].filter(Boolean).join(' · ') || '—' }}
            </div>
            <div class="font-mono text-xs text-gray-400">{{ record.userId }}</div>
          </template>
          <template v-else-if="column.key === 'contactInfo'">
            <div>{{ record.phone || '—' }}</div>
            <div class="text-xs text-gray-500">{{ record.email || '—' }}</div>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-access:code="'member:tenant-member:status'"
              :checked="record.status === 1"
              :request="(checked: boolean) => handleStatus(record, checked)"
            />
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button
              v-access:code="'member:tenant-member:edit'"
              size="small"
              type="link"
              @click="handleEdit(record)"
            >
              {{ $t('member.common.edit') }}
            </a-button>
            <a-button
              v-access:code="'member:tenant-member:points'"
              size="small"
              type="link"
              @click="handleAdjustPoints(record)"
            >
              {{ $t('member.list.addPoints') }}
            </a-button>
            <a-button
              v-access:code="'member:balance:adjust'"
              size="small"
              type="link"
              @click="handleAdjustBalance(record)"
            >
              {{ $t('operations.member.adjustBalance') }}
            </a-button>
            <a-button
              v-access:code="'member:tenant-member:reset-password'"
              size="small"
              type="link"
              @click="handleResetPassword(record)"
            >
              {{ $t('member.list.resetPassword') }}
            </a-button>
            <a-button
              v-access:code="'member:tenant-member:delete'"
              danger
              size="small"
              type="link"
              @click="handleDelete(record)"
            >
              {{ $t('member.common.delete') }}
            </a-button>
          </template>
        </template>
      </a-table>

      <a-modal
        v-model:open="editOpen"
        :confirm-loading="saving"
        :width="760"
        :title="$t('member.list.memberInfo')"
        @cancel="handleEditCancel"
        @ok="handleSave"
      >
        <a-descriptions v-if="selectedMember" :column="3" class="mb-4" size="small" bordered>
          <a-descriptions-item :label="$t('member.list.registerAt')">
            {{ selectedMember.registerAt || '-' }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('member.list.registerIp')">
            {{ selectedMember.registerIp || '-' }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('member.list.currentPoints')">
            {{ selectedMember.points }}
          </a-descriptions-item>
        </a-descriptions>
        <a-form :model="form" layout="vertical">
          <a-divider orientation="left" plain>{{ $t('member.list.accountInfo') }}</a-divider>
          <a-row :gutter="16">
            <a-col :span="12" :xs="24" :sm="12">
              <a-form-item
                :label="$t('member.list.userId')"
                :extra="$t('member.list.tenantGeneratedId')"
              >
                <a-input
                  :value="selectedMember?.userId"
                  disabled
                  :placeholder="$t('member.list.saveGenerated')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12" :xs="24" :sm="12">
              <a-form-item :label="$t('member.list.username')" required data-field="username">
                <a-input
                  v-model:value="form.username"
                  :placeholder="$t('member.list.validateAccount')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12" :xs="24" :sm="12">
              <a-form-item
                :label="$t('member.list.password')"
                :required="!selectedMember"
                data-field="password"
              >
                <a-input-password
                  v-model:value="form.password"
                  :placeholder="$t('member.list.passwordEditPlaceholder')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12" :xs="24" :sm="12">
              <a-form-item :label="$t('member.common.status')" data-field="status">
                <a-radio-group v-model:value="form.status">
                  <a-radio :value="1">{{ $t('member.common.enabled') }}</a-radio>
                  <a-radio :value="2">{{ $t('member.common.disabled') }}</a-radio>
                </a-radio-group>
              </a-form-item>
            </a-col>
          </a-row>

          <a-divider orientation="left" plain>{{ $t('member.list.basicProfile') }}</a-divider>
          <a-row :gutter="16">
            <a-col :span="12" :xs="24" :sm="12">
              <a-form-item :label="$t('member.list.nickname')" data-field="nickname">
                <a-input
                  v-model:value="form.nickname"
                  allow-clear
                  :placeholder="$t('member.list.validateNickname')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12" :xs="24" :sm="12">
              <a-form-item :label="$t('member.list.realName')" data-field="realName">
                <a-input
                  v-model:value="form.realName"
                  allow-clear
                  :placeholder="$t('member.list.validateRealName')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12" :xs="24" :sm="12">
              <a-form-item :label="$t('member.list.gender')" data-field="gender">
                <a-radio-group v-model:value="form.gender">
                  <a-radio :value="0">{{ $t('member.gender.unknown') }}</a-radio>
                  <a-radio :value="1">{{ $t('member.gender.male') }}</a-radio>
                  <a-radio :value="2">{{ $t('member.gender.female') }}</a-radio>
                </a-radio-group>
              </a-form-item>
            </a-col>
            <a-col :span="12" :xs="24" :sm="12">
              <a-form-item :label="$t('member.list.birthday')" data-field="birthday">
                <a-date-picker
                  v-model:value="form.birthday"
                  :presets="datePickerPresets"
                  class="w-full"
                  :placeholder="$t('member.list.selectBirthday')"
                  value-format="YYYY-MM-DD"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12" :xs="24" :sm="12">
              <a-form-item :label="$t('member.list.phone')" data-field="phone">
                <a-input
                  v-model:value="form.phone"
                  allow-clear
                  :placeholder="$t('member.list.validatePhone')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="12" :xs="24" :sm="12">
              <a-form-item :label="$t('member.list.email')" data-field="email">
                <a-input
                  v-model:value="form.email"
                  allow-clear
                  :placeholder="$t('member.list.validateEmail')"
                />
              </a-form-item>
            </a-col>
            <a-col :span="24">
              <a-form-item :label="$t('member.list.avatar')">
                <div class="flex w-full flex-wrap items-center gap-3">
                  <a-avatar :size="64" :src="avatarPreviewUrl">
                    {{ form.nickname?.slice(0, 1) || form.username.slice(0, 1) }}
                  </a-avatar>
                  <a-upload
                    accept=".jpg,.jpeg,.png,.webp,image/jpeg,image/png,image/webp"
                    :before-upload="handleAvatarSelect"
                    :disabled="saving"
                    :show-upload-list="false"
                  >
                    <a-button>
                      <template #icon><IconifyIcon icon="lucide:image-up" /></template>
                      {{
                        avatarPreviewUrl
                          ? $t('member.list.changeAvatar')
                          : $t('member.list.selectAvatar')
                      }}
                    </a-button>
                  </a-upload>
                  <a-tooltip v-if="avatarPreviewUrl" :title="$t('member.list.removeAvatar')">
                    <a-button danger type="text" @click="handleAvatarRemove">
                      <template #icon><IconifyIcon icon="lucide:trash-2" /></template>
                    </a-button>
                  </a-tooltip>
                  <span class="text-xs text-muted-foreground">{{
                    $t('member.list.avatarFormats')
                  }}</span>
                </div>
              </a-form-item>
            </a-col>
          </a-row>

          <a-divider orientation="left" plain>{{ $t('member.list.memberAttributes') }}</a-divider>
          <a-form-item :label="$t('member.list.level')" data-field="levelId">
            <a-select
              v-model:value="form.levelId"
              allow-clear
              :placeholder="$t('member.list.selectLevel')"
            >
              <a-select-option
                v-for="level in levelList"
                :key="level.id"
                :disabled="level.status !== 1"
                :value="level.id"
              >
                {{ level.name }}{{ level.status === 1 ? '' : $t('member.list.disabledSuffix') }}
              </a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('operations.member.groupName')" data-field="groupId">
            <a-select
              v-model:value="form.groupId"
              allow-clear
              :placeholder="$t('operations.member.selectGroup')"
            >
              <a-select-option v-for="group in groupList" :key="group.id" :value="group.id">
                {{ group.name }}
              </a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('member.list.remark')" data-field="remark">
            <a-textarea
              v-model:value="form.remark"
              :maxlength="500"
              :rows="3"
              :placeholder="$t('member.list.validateRemark')"
              show-count
            />
          </a-form-item>
        </a-form>
      </a-modal>

      <a-modal
        v-model:open="avatarCropOpen"
        :confirm-loading="avatarCropping"
        :width="548"
        centered
        destroy-on-close
        :title="$t('member.list.uploadCropTitle')"
        @cancel="handleAvatarCropCancel"
        @ok="handleAvatarCropConfirm"
      >
        <VCropper
          v-if="avatarCropSource"
          ref="avatarCropperRef"
          :img="avatarCropSource"
          aspect-ratio="1:1"
          class="member-avatar-cropper"
        />
      </a-modal>

      <a-modal
        v-model:open="pointsOpen"
        :confirm-loading="pointsAdjusting"
        :closable="!pointsAdjusting"
        :mask-closable="false"
        :keyboard="!pointsAdjusting"
        :cancel-button-props="{ disabled: pointsAdjusting }"
        :title="$t('member.list.addPoints')"
        @ok="handleAdjustPointsSubmit"
      >
        <a-descriptions :column="2" class="mb-4" size="small" bordered>
          <a-descriptions-item :label="$t('member.list.member')">
            {{ pointsTarget?.nickname || pointsTarget?.username || '-' }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('member.list.currentPoints')">
            {{ pointsTarget?.points ?? 0 }}
          </a-descriptions-item>
        </a-descriptions>
        <a-form layout="vertical">
          <a-form-item :label="$t('member.list.points')" required>
            <a-input-number
              v-model:value="pointsForm.points"
              :disabled="pointsAdjusting"
              :min="1"
              :precision="0"
              class="w-full"
              :placeholder="$t('member.list.pointsPlaceholder')"
            />
          </a-form-item>
          <a-form-item :label="$t('member.list.adjustReason')" required>
            <a-textarea
              v-model:value="pointsForm.reason"
              :disabled="pointsAdjusting"
              :maxlength="255"
              :rows="3"
              :placeholder="$t('member.list.validateReason')"
              show-count
            />
          </a-form-item>
        </a-form>
      </a-modal>

      <a-modal
        v-model:open="resetOpen"
        :confirm-loading="resetting"
        :title="$t('member.list.resetPassword')"
        @ok="handleResetPasswordSubmit"
      >
        <a-form layout="vertical">
          <a-form-item
            :label="$t('member.list.resetPasswordLabel', { name: resetTarget?.username || '' })"
          >
            <a-input-password
              v-model:value="resetPassword"
              autocomplete="new-password"
              :placeholder="$t('member.list.validateNewPassword')"
            />
          </a-form-item>
        </a-form>
      </a-modal>

      <a-modal
        v-model:open="groupOpen"
        :confirm-loading="groupSaving"
        :title="$t('operations.member.bulkSetGroup')"
        @ok="handleBulkGroupSubmit"
      >
        <a-alert
          class="mb-4"
          :message="$t('operations.member.selectedMembers', { count: selectedRowKeys.length })"
          show-icon
          type="info"
        />
        <a-select
          v-model:value="selectedGroupId"
          allow-clear
          class="w-full"
          :placeholder="$t('operations.member.noGroupHint')"
        >
          <a-select-option v-for="group in groupList" :key="group.id" :value="group.id">
            {{ group.name }}
          </a-select-option>
        </a-select>
      </a-modal>

      <a-modal
        v-model:open="balanceOpen"
        :confirm-loading="balanceSaving"
        :title="$t('operations.member.adjustBalance')"
        @ok="handleAdjustBalanceSubmit"
      >
        <a-descriptions :column="2" class="mb-4" bordered size="small">
          <a-descriptions-item :label="$t('operations.member.username')">
            {{ balanceTarget?.username || '-' }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('operations.member.currentBalance')">
            {{ balanceTarget?.balance ?? 0 }}
          </a-descriptions-item>
        </a-descriptions>
        <a-form layout="vertical">
          <a-form-item :label="$t('operations.member.adjustAmount')" required>
            <a-input-number v-model:value="balanceForm.amount" class="w-full" />
          </a-form-item>
          <a-form-item :label="$t('operations.member.bizNo')" required>
            <a-input v-model:value="balanceForm.bizNo" />
          </a-form-item>
          <a-form-item :label="$t('operations.common.reason')" required>
            <a-textarea v-model:value="balanceForm.reason" :rows="3" />
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
getMemberGroupListApi,
