<script lang="ts" setup>
import type { MemberApi } from '#/api/member/member';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { message, Modal } from 'ant-design-vue';

import {
  deleteMemberApi,
  getMemberGroupListApi,
  getMemberLevelListApi,
  getMemberListApi,
  importMembersApi,
  resetMemberMfaApi,
  setMemberStatusApi,
} from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowMore from '#/components/table-row-more.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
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
    ellipsis: true,
    key: 'memberInfo',
    title: $t('member.list.memberInfo'),
    width: 250,
  },
  {
    ellipsis: true,
    key: 'contactInfo',
    title: $t('member.list.contactInfo'),
    width: LIST_WIDTH.emailWithBadge,
  },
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
  { fixed: 'right' as const, key: 'action', title: $t('member.common.actions'), width: 150 },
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
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      keyword: applied.value.searchForm.keyword || undefined,
      groupId: applied.value.searchForm.groupId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.searchForm.status,
    };
    const data = await getMemberListApi(listParams);
    if (!isCurrent()) return;
    setListExport('member', listParams, data);

    dataSource.value = data.items;
    searchableFields.value = data.searchableFields ?? [];
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getMemberListApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (isCurrent()) loading.value = false;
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

// 会员丢了验证器又没有恢复码时，由商家重置二次验证；会员的全部会话随之失效。
function handleResetMfa(record: MemberApi.MemberItem) {
  Modal.confirm({
    content: $t('member.list.resetMfaConfirm', { name: record.username }),
    title: $t('member.list.resetMfa'),
    async onOk() {
      await resetMemberMfaApi(record.id);
      message.success($t('member.list.resetMfaDone'));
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

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

onMounted(() => Promise.all([loadData(), loadLevelOptions(), loadGroupOptions()]));

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}
const initialListSearch = { ...searchForm };
const {
  applied,
  beginRequest,
  refresh,
  search: handleListSearch,
} = useListQuery({
  filters: () => ({ searchForm, extraFilters }),
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});
function handleListReset() {
  resetListFilters(extraFilters);
  Object.assign(searchForm, initialListSearch);
  handleListSearch();
}

useFieldAccess('member:tenant-member');

const editor = ref<InstanceType<typeof MemberEditor>>();
const pointsDialog = ref<InstanceType<typeof PointsDialog>>();
const passwordDialog = ref<InstanceType<typeof PasswordDialog>>();
const groupDialog = ref<InstanceType<typeof GroupDialog>>();
const balanceDialog = ref<InstanceType<typeof BalanceDialog>>();
async function reloadAfterGroup() {
  clearBatchSelection();
  await loadData();
}
function moreActions(record: MemberApi.MemberItem) {
  return [
    {
      key: 'points',
      access: 'member:tenant-member:points',
      label: $t('member.list.addPoints'),
      run: () => pointsDialog.value?.open(record),
    },
    {
      key: 'adjust',
      access: 'member:balance:adjust',
      label: $t('operations.member.adjustBalance'),
      run: () => balanceDialog.value?.open(record),
    },
    {
      key: 'reset-password',
      access: 'member:tenant-member:reset-password',
      label: $t('member.list.resetPassword'),
      run: () => passwordDialog.value?.open(record),
    },
    {
      key: 'reset-mfa',
      access: 'member:tenant-member:reset-mfa',
      label: $t('member.list.resetMfa'),
      run: () => handleResetMfa(record),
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

      <ListCreateButton v-access:code="'member:tenant-member:add'" @click="editor?.open()">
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

      <a-button
        v-access:code="'member:group:edit'"
        :disabled="selectedRowKeys.length === 0"
        @click="groupDialog?.open()"
      >
        {{ $t('operations.member.bulkSetGroup') }}
      </a-button>
    </template>
    <a-table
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
        <template v-if="column.key === 'memberInfo'">
          <div class="truncate font-medium" :title="record.username">{{ record.username }}</div>
          <div
            class="truncate text-xs text-gray-500"
            :title="[record.nickname, record.realName].filter(Boolean).join(' · ')"
          >
            {{ [record.nickname, record.realName].filter(Boolean).join(' · ') || '—' }}
          </div>
          <div class="truncate font-mono text-xs text-gray-400">{{ record.userId }}</div>
        </template>
        <template v-else-if="column.key === 'contactInfo'">
          <div class="truncate">{{ record.phone || '—' }}</div>
          <div class="flex min-w-0 items-center gap-1 text-xs text-gray-500">
            <span class="min-w-0 truncate" :title="record.email">{{ record.email || '—' }}</span>
            <a-tag
              v-if="record.email"
              :color="record.emailVerified ? 'green' : 'default'"
              class="!me-0 max-w-[40%] shrink-0 truncate"
              :title="
                record.emailVerified
                  ? $t('member.list.emailVerified')
                  : $t('member.list.emailUnverified')
              "
            >
              {{
                record.emailVerified
                  ? $t('member.list.emailVerified')
                  : $t('member.list.emailUnverified')
              }}
            </a-tag>
          </div>
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'member:tenant-member:edit'"
            :checked="record.status === 1"
            :request="(checked: boolean) => handleStatus(record, checked)"
          />
        </template>
        <template v-else-if="column.key === 'action'">
          <a-button
            v-access:code="'member:tenant-member:edit'"
            size="small"
            type="link"
            @click="editor?.open(record)"
          >
            {{ $t('member.common.edit') }}
          </a-button>
          <TableRowMore :items="moreActions(record as MemberApi.MemberItem)" />
        </template>
      </template>
    </a-table>

    <MemberEditor ref="editor" :level-list="levelList" :group-list="groupList" :reload="loadData" />
    <PointsDialog ref="pointsDialog" :reload="loadData" />
    <PasswordDialog ref="passwordDialog" />
    <GroupDialog
      ref="groupDialog"
      :group-list="groupList"
      :selected-ids="selectedIds"
      :reload="reloadAfterGroup"
    />
    <BalanceDialog ref="balanceDialog" :reload="loadData" />
  </BusinessDataView>
</template>
