<script lang="ts" setup>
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
  resetMemberMfaApi,
  setMemberStatusApi,
} from '#/api/member/member';
import { createExportTaskApi } from '#/api/system/operations';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListTotal } from '#/composables/use-list-total';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';

import BalanceDialog from './components/balance-dialog.vue';
import GroupDialog from './components/group-dialog.vue';
import MemberEditor from './components/member-editor.vue';
import PasswordDialog from './components/password-dialog.vue';
import PointsDialog from './components/points-dialog.vue';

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

const router = useRouter();

const loading = ref(false);

const dataSource = ref<MemberApi.MemberItem[]>([]);

const exporting = ref(false);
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
  { ellipsis: true, key: 'memberInfo', title: $t('member.list.memberInfo'), width: 250 },
  { ellipsis: true, key: 'contactInfo', title: $t('member.list.contactInfo'), width: 220 },
  { dataIndex: 'levelName', title: $t('member.list.level'), width: 120 },
  { dataIndex: 'groupName', title: $t('operations.member.groupName'), width: 120 },
  { dataIndex: 'points', title: $t('member.list.points'), width: 100 },
  { dataIndex: 'balance', title: $t('operations.member.balance'), width: 120 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'lastLoginAt',
    title: $t('member.list.lastLogin'),
    width: 180,
  },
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
    const listParams = {
      ...buildListFilterParams(extraFilters),
      keyword: searchForm.keyword || undefined,
      groupId: searchForm.groupId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
    };
    const data = await getMemberListApi(listParams);
    dataSource.value = data.items;
    searchableFields.value = data.searchableFields ?? [];
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getMemberListApi({ ...listParams, exactTotal: true }, options),
    );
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

const editor = ref<InstanceType<typeof MemberEditor>>();
const pointsDialog = ref<InstanceType<typeof PointsDialog>>();
const passwordDialog = ref<InstanceType<typeof PasswordDialog>>();
const groupDialog = ref<InstanceType<typeof GroupDialog>>();
const balanceDialog = ref<InstanceType<typeof BalanceDialog>>();
async function reloadAfterGroup() {
  clearBatchSelection();
  await loadData();
}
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
          <a-button type="primary" @click="handleListSearch">
            {{ $t('member.common.search') }}
          </a-button>
          <a-button class="ms-2" @click="handleListReset">{{ $t('member.common.reset') }}</a-button>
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
        status-access-code="member:tenant-member:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
      <div class="flex items-center gap-2">
        <a-button
          v-access:code="'member:group:edit'"
          :disabled="selectedRowKeys.length === 0"
          @click="groupDialog?.open()"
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
          {{ $t('operations.common.exportAll') }}
        </a-button>
        <a-button v-access:code="'member:tenant-member:add'" type="primary" @click="editor?.open()">
          <template #icon><IconifyIcon icon="lucide:plus" /></template>
          {{ $t('member.list.add') }}
        </a-button>
      </div>
    </template>
    <a-table
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showTotal: (total: number) => listTotal.text(total),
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
              class="shrink-0"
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
          <a-button
            v-access:code="'member:tenant-member:points'"
            size="small"
            type="link"
            @click="pointsDialog?.open(record)"
          >
            {{ $t('member.list.addPoints') }}
          </a-button>
          <a-button
            v-access:code="'member:balance:adjust'"
            size="small"
            type="link"
            @click="balanceDialog?.open(record)"
          >
            {{ $t('operations.member.adjustBalance') }}
          </a-button>
          <a-button
            v-access:code="'member:tenant-member:reset-password'"
            size="small"
            type="link"
            @click="passwordDialog?.open(record)"
          >
            {{ $t('member.list.resetPassword') }}
          </a-button>
          <a-button
            v-access:code="'member:tenant-member:reset-mfa'"
            size="small"
            type="link"
            @click="handleResetMfa(record)"
          >
            {{ $t('member.list.resetMfa') }}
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
