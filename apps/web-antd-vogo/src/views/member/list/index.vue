<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { MemberApi } from '#/api/member/member';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { IconifyIcon } from '@vben/icons';

import { message, Modal } from 'ant-design-vue';

import {
  deleteMemberApi,
  getMemberGroupListApi,
  getMemberLevelListApi,
  getMemberListApi,
  importMembersApi,
  setMemberStatusApi,
} from '#/api/member/member';
import AccountSecurity from '#/components/account-security/index.vue';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';

import BalanceDialog from './components/balance-dialog.vue';
import GroupDialog from './components/group-dialog.vue';
import MemberEditor from './components/member-editor.vue';
import PasswordDialog from './components/password-dialog.vue';
import PointsDialog from './components/points-dialog.vue';

defineOptions({ name: 'TenantMemberList' });
const { listExport, setListExport } = useListExport();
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

const router = useRouter();
const security = ref<InstanceType<typeof AccountSecurity>>();
const securityOpen = ref(false);
const loading = ref(false);

const dataSource = ref<MemberApi.MemberItem[]>([]);

const importing = ref(false);

const levelList = ref<MemberApi.LevelItem[]>([]);
const groupList = ref<MemberApi.GroupItem[]>([]);

const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const listTotal = useListTotal();
const searchForm = reactive({
  groupId: undefined as string | undefined,
  keyword: '',
  status: undefined as number | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'username',
    title: $t('member.list.username'),
    width: LIST_WIDTH.account,
  },
  { dataIndex: 'userId', title: $t('member.list.userId'), width: LIST_WIDTH.memberUserId },
  { dataIndex: 'nickname', title: $t('member.list.nickname'), width: LIST_WIDTH.personName },
  { dataIndex: 'realName', title: $t('member.list.realName'), width: LIST_WIDTH.personName },
  { dataIndex: 'phone', title: $t('member.list.phone'), width: LIST_WIDTH.phone },
  { dataIndex: 'email', title: $t('member.list.email'), width: LIST_WIDTH.email },
  { dataIndex: 'emailVerified', title: $t('listColumns.emailVerification'), width: 120 },
  { dataIndex: 'levelName', title: $t('member.list.level'), width: 160 },
  { dataIndex: 'groupName', title: $t('operations.member.groupName'), width: 160 },
  { dataIndex: 'points', align: 'right' as const, title: $t('member.list.points'), width: 100 },
  {
    dataIndex: 'balance',
    align: 'right' as const,
    title: $t('operations.member.balance'),
    width: 120,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'lastLoginAt',
    title: $t('member.list.lastLogin'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('member.common.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  createActionColumn('more'),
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
  const sortRequest = sorting.start();
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      keyword: applied.value.searchForm.keyword || undefined,
      groupId: applied.value.searchForm.groupId,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.searchForm.status,
    };
    const data = await getMemberListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('member', listParams, data);

    dataSource.value = data.items;
    searchableFields.value = data.searchableFields ?? [];
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getMemberListApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (sortRequest.finish()) loading.value = false;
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

function handleDelete(record: MemberApi.MemberItem) {
  Modal.confirm({
    content: $t('member.list.deleteConfirm', { name: record.username }),
    title: $t('member.list.confirmDelete'),
    async onOk() {
      await deleteMemberApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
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

function handleTableChange(pag: TablePaginationConfig) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  loadData();
}

onMounted(() => Promise.all([loadData(), loadLevelOptions(), loadGroupOptions()]));

function handleDataViewChange() {
  sorting.reset(true);
  listExport.value = undefined;
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}
const initialListSearch = { ...searchForm };
const {
  sorting,
  applied,
  refresh,
  search: handleListSearch,
} = useListQuery({
  filters: () => ({ searchForm, extraFilters }),
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});
function handleListReset() {
  sorting.reset();
  resetListFilters(extraFilters);
  Object.assign(searchForm, initialListSearch);
  handleListSearch();
}

useFieldAccess('member:tenant-member');

const activeMember = ref<MemberApi.MemberItem>();
const editorOpen = ref(false);
const pointsOpen = ref(false);
const passwordOpen = ref(false);
const groupOpen = ref(false);
const balanceOpen = ref(false);
const memberDialogs = {
  balance: balanceOpen,
  editor: editorOpen,
  password: passwordOpen,
  points: pointsOpen,
  security: securityOpen,
};

function openMemberDialog(dialog: keyof typeof memberDialogs, record?: MemberApi.MemberItem) {
  activeMember.value = record;
  memberDialogs[dialog].value = true;
}
async function reloadAfterGroup() {
  clearBatchSelection();
  await loadData();
}
const detail = ref<MemberApi.MemberItem>();
function moreActions(record: MemberApi.MemberItem) {
  return [
    {
      key: 'security',
      access: 'member:tenant-member:security',
      label: $t('security.title'),
      run: () => openMemberDialog('security', record),
    },
    {
      key: 'forcePasswordChange',
      access: 'member:tenant-member:force-password-change',
      label: $t(
        record.passwordChangeRequested
          ? 'system.user.passwordChange.cancel'
          : 'system.user.passwordChange.require',
      ),
      disabled: !record.hasLocalPassword || record.passwordChangeRequested === undefined,
      title: record.hasLocalPassword ? undefined : $t('security.noPassword'),
      run: () =>
        security.value?.confirm(record.passwordChangeRequested ? 'cancel' : 'require', record),
    },
    {
      key: 'lock',
      access: record.isLocked ? 'member:tenant-member:unlock' : 'member:tenant-member:lock',
      label: $t(record.isLocked ? 'system.texts.unlock' : 'system.texts.lock'),
      run: () => security.value?.confirm(record.isLocked ? 'unlock' : 'lock', record),
    },
    {
      key: 'kick',
      access: 'member:tenant-member:kick',
      label: $t('security.kick'),
      run: () => security.value?.confirm('kick', record),
    },
    {
      key: 'log',
      access: 'member:login-log:list',
      label: $t('system.texts.loginLogs'),
      run: () => router.push({ path: '/member/login-log', query: { account: record.username } }),
    },
    {
      key: 'points',
      access: 'member:tenant-member:points',
      label: $t('member.list.addPoints'),
      run: () => openMemberDialog('points', record),
    },
    {
      key: 'adjust',
      access: 'member:balance:adjust',
      label: $t('operations.member.adjustBalance'),
      run: () => openMemberDialog('balance', record),
    },
    {
      key: 'reset-password',
      access: 'member:tenant-member:reset-password',
      label: $t('member.list.resetPassword'),
      disabled: !record.hasLocalPassword,
      title: record.hasLocalPassword ? undefined : $t('security.noPassword'),
      run: () => openMemberDialog('password', record),
    },
    {
      key: 'reset-mfa',
      access: 'member:tenant-member:reset-mfa',
      label: $t('member.list.resetMfa'),
      disabled: !record.mfaEnabled,
      title: record.mfaEnabled ? undefined : $t('core.mfa.statusDisabled'),
      run: () => security.value?.confirm('reset-mfa', record),
    },
    {
      key: 'delete',
      access: 'member:tenant-member:delete',
      label: $t('member.common.delete'),
      run: () => handleDelete(record),
      danger: true,
    },
  ];
}
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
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
          <DictSelect
            v-model:value="searchForm.status"
            allow-clear
            :placeholder="$t('member.common.select')"
            style="width: 120px"
            type="sys_common_status"
            value-type="number"
          />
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
            :model-value="extraFilters"
            :fields="completeFilterFields"
            @search="handleListSearch"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleListReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <a-upload
        accept=".csv,text/csv"
        :before-upload="handleImport"
        :disabled="importing"
        :show-upload-list="false"
      >
        <a-button v-access:code="'member:tenant-member:import'" :loading="importing">
          <template #icon><IconifyIcon icon="lucide:upload" /> </template>
          {{ $t('member.list.import') }}
        </a-button>
      </a-upload>

      <ListCreateButton
        v-access:code="'member:tenant-member:add'"
        @click="openMemberDialog('editor')"
      >
        {{ $t('member.list.add') }}
      </ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="member:tenant-member:delete"
        :loading-action="batchLoadingAction"
        :selected-count="selectedRowKeys.length"
        status-access-code="member:tenant-member:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />

      <AccountSecurity
        ref="security"
        v-model:open="securityOpen"
        member
        :record="activeMember"
        :ids="selectedIds"
        :busy="!!batchLoadingAction || loading"
        @success="reloadAfterGroup"
      />
      <a-button
        v-access:code="'member:group:edit'"
        :disabled="selectedRowKeys.length === 0"
        @click="groupOpen = true"
      >
        {{ $t('operations.member.bulkSetGroup') }}
      </a-button>
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="member"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showTotal: listTotal.text,
        showSizeChanger: true,
      }"
      :row-selection="batchRowSelection"
      :scroll="{ x: 'max-content' }"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template
          v-if="['userId', 'nickname', 'realName', 'phone', 'email'].includes(column.dataIndex)"
        >
          {{ record[column.dataIndex] || '—' }}
        </template>
        <template v-else-if="column.dataIndex === 'emailVerified'">
          <a-tag v-if="record.email" :color="record.emailVerified ? 'green' : 'default'">
            {{
              record.emailVerified
                ? $t('member.list.emailVerified')
                : $t('member.list.emailUnverified')
            }}
          </a-tag>
          <span v-else>—</span>
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'member:tenant-member:edit'"
            :checked="record.status === 1"
            :request="(checked: boolean) => handleStatus(record, checked)"
          />
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'detail',
              label: $t('system.texts.details'),
              run: () => {
                detail = record;
              },
            },
            {
              key: 'editor',
              label: $t('member.common.edit'),
              access: 'member:tenant-member:edit',
              run: () => openMemberDialog('editor', record),
            },
            ...moreActions(record as MemberApi.MemberItem),
          ]"
        />
      </template>
    </a-table>

    <a-drawer
      :open="!!detail"
      :title="$t('system.texts.details')"
      width="min(620px, 100vw)"
      @close="detail = undefined"
    >
      <a-descriptions v-if="detail" bordered :column="1" size="small">
        <a-descriptions-item
          v-for="item in [
            'username',
            'userId',
            'nickname',
            'realName',
            'phone',
            'email',
            'levelName',
            'groupName',
            'points',
            'balance',
          ] as const"
          :key="item"
          :label="columns.find((col) => 'dataIndex' in col && col.dataIndex === item)?.title"
        >
          {{ detail[item] === '' ? '—' : (detail[item] ?? '—') }}
        </a-descriptions-item>
      </a-descriptions>
    </a-drawer>
    <MemberEditor
      v-model:open="editorOpen"
      :level-list="levelList"
      :group-list="groupList"
      :record="activeMember"
      :reload="loadData"
    />
    <PointsDialog v-model:open="pointsOpen" :record="activeMember" :reload="loadData" />
    <PasswordDialog v-model:open="passwordOpen" :record="activeMember" />
    <GroupDialog
      v-model:open="groupOpen"
      :group-list="groupList"
      :selected-ids="selectedIds"
      :reload="reloadAfterGroup"
    />
    <BalanceDialog v-model:open="balanceOpen" :record="activeMember" :reload="loadData" />
  </BusinessDataView>
</template>
