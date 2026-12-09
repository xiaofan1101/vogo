<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteMemberGroupApi,
  getMemberGroupListApi,
  getMemberMenuListApi,
  type MemberApi,
  saveMemberGroupApi,
  setMemberGroupStatusApi,
} from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import {
  buildListFilterParams,
  type ListFilterField,
  type ListFilterValues,
  resetListFilters,
} from '#/utils/list-filters';

defineOptions({ name: 'TenantMemberGroup' });
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('memberGroup', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const loading = ref(false);
const saving = ref(false);
const open = ref(false);
const rows = ref<MemberApi.GroupItem[]>([]);
const menus = ref<MemberApi.MenuItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const search = reactive({ keyword: '', status: undefined as number | undefined });
const form = reactive({
  code: '',
  id: undefined as string | undefined,
  menuIds: [] as string[],
  name: '',
  remark: '',
  sort: 0,
  status: 1,
});
const columns = computed(() => [
  { dataIndex: 'name', title: $t('operations.member.groupName'), width: 200 },
  { dataIndex: 'code', title: $t('operations.common.code'), width: 160 },
  { dataIndex: 'menuIds', title: $t('operations.member.menuPermissions'), width: 260 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: 90 },
  { dataIndex: 'sort', title: $t('operations.common.sort'), width: 90 },
  ...createAuditColumns(),
  { key: 'action', title: $t('operations.common.actions'), width: 160 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<MemberApi.GroupItem>({
  deleteRequest: deleteMemberGroupApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setMemberGroupStatusApi(ids, enabled ? 1 : 2),
});

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

async function loadData() {
  loading.value = true;
  try {
    const [groupData, menuData] = await Promise.all([
      getMemberGroupListApi({
        ...buildListFilterParams(extraFilters),
        ...search,
        page: pagination.current,
        pageSize: pagination.pageSize,
      }),
      getMemberMenuListApi(),
    ]);
    rows.value = groupData.items;
    pagination.total = groupData.total;
    menus.value = menuData.items;
  } finally {
    loading.value = false;
  }
}

async function changeStatus(record: MemberApi.GroupItem, checked: boolean) {
  await setMemberGroupStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('operations.common.operationSuccess'));
}

function edit(record?: MemberApi.GroupItem) {
  Object.assign(
    form,
    record
      ? { ...record, menuIds: [...record.menuIds] }
      : { code: '', id: undefined, menuIds: [], name: '', remark: '', sort: 0, status: 1 },
  );
  open.value = true;
}

async function save() {
  if (!form.name.trim() || !form.code.trim()) {
    message.warning($t('operations.common.completeRequired'));
    return;
  }
  saving.value = true;
  try {
    await saveMemberGroupApi(form);
    message.success($t('operations.common.operationSuccess'));
    open.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function remove(record: MemberApi.GroupItem) {
  Modal.confirm({
    title: $t('operations.common.confirm'),
    content: $t('operations.member.deleteGroupConfirm', { name: record.name }),
    async onOk() {
      await deleteMemberGroupApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      await loadData();
    },
  });
}

onMounted(loadData);
const initialListSearch = { ...search };
function handleListSearch() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}
function handleListReset() {
  resetListFilters(extraFilters);
  Object.assign(search, initialListSearch);
  handleListSearch();
}

useFieldAccess('member:group');
</script>

<template>
  <BusinessDataView
    :title="$t('operations.member.groupTitle')"
    resource="member:group"
    :fields="[
      { key: 'name', title: $t('operations.member.groupName') },
      { key: 'code', title: $t('operations.common.code') },
    ]"
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <template #search>
      <a-form
        v-access:code="'member:group:list'"
        layout="inline"
        @submit.prevent="handleListSearch"
      >
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input v-model:value="search.keyword" allow-clear />
        </a-form-item>
        <a-form-item :label="$t('listFilter.status')">
          <a-select
            v-model:value="search.status"
            allow-clear
            :placeholder="$t('listFilter.all')"
            style="width: 120px"
          >
            <a-select-option :value="1">{{ $t('operations.common.enabled') }}</a-select-option>
            <a-select-option :value="2">{{ $t('operations.common.disabled') }}</a-select-option>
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
          <a-button type="primary" html-type="submit">{{ $t('common.search') }}</a-button>
          <a-button class="ml-2" @click="handleListReset">{{ $t('common.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <div v-access:code="'member:group:list'" class="flex flex-wrap items-center gap-2">
        <TableBatchActions
          allow-delete
          allow-status
          delete-access-code="member:group:delete"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="member:group:edit"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
          @disable="handleBatchStatus(false)"
          @enable="handleBatchStatus(true)"
        />
        <a-button v-access:code="'member:group:add'" type="primary" @click="edit()">
          {{ $t('operations.common.add') }}
        </a-button>
      </div>
    </template>
    <div v-access:code="'member:group:list'">
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        :row-selection="batchRowSelection"
        row-key="id"
        @change="
          (page: any) => {
            pagination.current = page.current || 1;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'menuIds'">{{ record.menuIds.length }}</template>
          <template v-else-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-access:code="'member:group:edit'"
              :checked="record.status === 1"
              :request="(checked: boolean) => changeStatus(record, checked)"
            />
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space>
              <a-button
                v-access:code="'member:group:edit'"
                size="small"
                type="link"
                @click="edit(record)"
              >
                {{ $t('operations.common.edit') }}
              </a-button>
              <a-button
                v-access:code="'member:group:delete'"
                danger
                size="small"
                type="link"
                @click="remove(record)"
              >
                {{ $t('operations.common.delete') }}
              </a-button>
            </a-space>
          </template>
        </template>
      </a-table>

      <a-modal
        v-model:open="open"
        :confirm-loading="saving"
        :title="form.id ? $t('operations.member.editGroup') : $t('operations.member.addGroup')"
        @ok="save"
      >
        <a-form :label-col="{ span: 6 }" :model="form">
          <a-form-item :label="$t('operations.member.groupName')" required data-field="name">
            <a-input v-model:value="form.name" />
          </a-form-item>
          <a-form-item :label="$t('operations.common.code')" required data-field="code">
            <a-input v-model:value="form.code" />
          </a-form-item>
          <a-form-item :label="$t('operations.member.menuPermissions')" data-field="menuIds">
            <a-select v-model:value="form.menuIds" mode="multiple" option-filter-prop="label">
              <a-select-option
                v-for="menu in menus"
                :key="menu.id"
                :label="menu.name"
                :value="menu.id"
              >
                {{ menu.name }}
              </a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('operations.common.sort')" data-field="sort">
            <a-input-number v-model:value="form.sort" :min="0" />
          </a-form-item>
          <a-form-item :label="$t('operations.common.status')" data-field="status">
            <a-select v-model:value="form.status">
              <a-select-option :value="1">{{ $t('operations.common.enabled') }}</a-select-option>
              <a-select-option :value="2">
                {{ $t('operations.common.disabled') }}
              </a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('operations.common.remark')" data-field="remark">
            <a-textarea v-model:value="form.remark" :rows="3" />
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
