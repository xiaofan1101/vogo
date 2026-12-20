<!-- vogo:generated -->
<script lang="ts" setup>
import type { AdminRoleApi } from './api';

import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useDictOptions } from '#/composables/use-dict-options';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import {
  buildListFilterParams,
  resetListFilters,
  setFilterCalendarRange,
  setFilterDateRange,
} from '#/utils/list-filters';
import { createManualOrderColumn } from '#/utils/manual-order-column';

import { deleteAdminRoleApi, getAdminRoleListApi, setAdminRoleStatusApi } from './api';
import { completeListFilterFields } from './complete-list-filter-fields';
import EditModal from './edit.vue';

// 与生成的菜单名一致：标签页缓存（keep-alive）按菜单名找页面组件。
defineOptions({ name: 'AdminRoleManagement' });

const loading = ref(false);
const dataSource = ref<AdminRoleApi.Item[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = ref<AdminRoleApi.ListParams>({});
// validFrom 的区间选择器的值是界面上看到的时间，查询时换算成接口的起止参数（见 useListQuery）。
const validFromRange = ref<[string, string]>();
// birthday 的区间选择器的值是界面上看到的日期，查询时换算成接口的起止参数（见 useListQuery）。
const birthdayRange = ref<[string, string]>();
const levelDictOptions = useDictOptions(() => 'sys_common_status');
const booleanOptions = computed(() => [
  { label: $t('listFilter.options.boolean.true'), value: true },
  { label: $t('listFilter.options.boolean.false'), value: false },
]);
// 「更多筛选」：创建时间区间，加上后端 listfilter/catalog.json 里 gencheck:admin-role 一项的字段（ID、创建人、修改人、修改时间）。
const extraFilters = reactive<ListFilterValues>({});
const extraFilterFields = computed<ListFilterField[]>(() => [
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);
const completeFilterFields = computed(() =>
  completeListFilterFields('gencheck:admin-role', extraFilterFields.value),
);
// 回收站列表显示的列，与后端回收站资源的 Fields 一致（值按列名返回）。
const deletedFields = computed(() => [
  { key: 'name', title: $t('gencheck.generated.admin_role.fields.name') },
  { key: 'code', title: $t('gencheck.generated.admin_role.fields.code') },
]);
const editOpen = ref(false);
const editRecordId = ref<null | string>(null);

const columns = computed(() => [
  {
    dataIndex: 'id',
    title: $t('gencheck.generated.admin_role.fields.id'),
    width: 200,
    fixed: 'left' as const,
  },
  {
    dataIndex: 'name',
    title: $t('gencheck.generated.admin_role.fields.name'),
    width: 220,
  },
  {
    dataIndex: 'code',
    title: $t('gencheck.generated.admin_role.fields.code'),
    width: 150,
  },
  {
    dataIndex: 'status',
    title: $t('gencheck.generated.admin_role.fields.status'),
    width: 100,
  },
  {
    ...createManualOrderColumn(),
    width: 90,
    align: 'right' as const,
  },
  ...createAuditColumns(),
  createActionColumn(2),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<AdminRoleApi.Item>({
  deleteRequest: deleteAdminRoleApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setAdminRoleStatusApi(ids, enabled ? 1 : 2),
});

const {
  applied,
  sorting,
  refresh,
  search: handleSearch,
} = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => {
    // 时间区间按界面时区转成 RFC 3339，日期区间是 YYYY-MM-DD；终点都不包含（时间加一秒、日期加一天）。
    const ranges: ListFilterValues = {};
    setFilterDateRange(ranges, 'validFromFrom', 'validFromTo', validFromRange.value);
    setFilterCalendarRange(ranges, 'birthdayFrom', 'birthdayTo', birthdayRange.value);
    return {
      ...searchForm.value,
      ...ranges,
      ...buildListFilterParams(extraFilters),
    };
  },
  load: loadData,
  pagination,
});

async function loadData() {
  const request = sorting.start();
  loading.value = true;
  try {
    const params = {
      ...applied.value,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const res = await getAdminRoleListApi(params);
    if (!request.accept()) return;
    dataSource.value = res.items;
    pagination.total = res.total;
  } finally {
    if (request.finish()) loading.value = false;
  }
}

function handleTableChange(pag: { current?: number; pageSize?: number }) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  loadData();
}

function handleDataViewChange() {
  sorting.reset(true);
  pagination.current = 1;
  void refresh();
}

function handleReset() {
  sorting.reset();
  searchForm.value = {};
  validFromRange.value = undefined;
  birthdayRange.value = undefined;
  resetListFilters(extraFilters);
  handleSearch();
}

function handleAdd() {
  editRecordId.value = null;
  editOpen.value = true;
}

// 编辑弹窗按 id 取完整数据，不用列表行：列表行只有进列表的字段。
function handleEdit(record: AdminRoleApi.Item) {
  editRecordId.value = record.id;
  editOpen.value = true;
}

function handleDelete(record: AdminRoleApi.Item) {
  Modal.confirm({
    title: $t('ui.actionMessage.deleteConfirm', [$t('gencheck.generated.admin_role.title')]),
    async onOk() {
      await deleteAdminRoleApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success(
        $t('ui.actionMessage.deleteSuccess', [$t('gencheck.generated.admin_role.title')]),
      );
      await loadData();
    },
  });
}

async function handleStatusChange(record: AdminRoleApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  await setAdminRoleStatusApi([record.id], status);
  record.status = status;
  message.success($t('ui.actionMessage.operationSuccess'));
}

onMounted(loadData);

// 字段权限：搜索项、表格列和编辑弹窗按角色对这个资源的字段设置隐藏或只读。
useFieldAccess('gencheck:admin-role');
</script>

<template>
  <BusinessDataView
    :title="$t('gencheck.generated.admin_role.title')"
    resource="gencheck:admin-role"
    :fields="deletedFields"
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.id')"
          data-field="id"
          data-field-query
        >
          <a-select
            v-model:value="searchForm.id"
            mode="tags"
            allow-clear
            :max-tag-count="2"
            :open="false"
            :token-separators="[',']"
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.id')])
            "
            style="min-width: 180px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.name')"
          data-field="name"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.name')])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.code')"
          data-field="code"
          data-field-query
        >
          <a-select
            v-model:value="searchForm.code"
            mode="tags"
            allow-clear
            :max-tag-count="2"
            :open="false"
            :token-separators="[',']"
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.code')])
            "
            style="min-width: 180px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.dataScope')"
          data-field="dataScope"
          data-field-query
        >
          <a-input-number
            v-model:value="searchForm.dataScope"
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.dataScope')])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.validFrom')"
          data-field="validFrom"
          data-field-query
        >
          <HistoryRangePicker v-model:value="validFromRange" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.status')"
          data-field="status"
          data-field-query
        >
          <DictSelect
            v-model:value="searchForm.status"
            allow-clear
            type="sys_common_status"
            value-type="number"
            :placeholder="$t('listFilter.all')"
            style="width: 150px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.sort')"
          data-field="sort"
          data-field-query
        >
          <a-input-number
            v-model:value="searchForm.sortFrom"
            :placeholder="$t('listFilter.minimum')"
            :min="1"
            :max="20"
          />
          <span class="mx-1">–</span>
          <a-input-number
            v-model:value="searchForm.sortTo"
            :placeholder="$t('listFilter.maximum')"
            :min="1"
            :max="20"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.remark')"
          data-field="remark"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.remark"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.admin_role.fields.remark')])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.isBuiltin')"
          data-field="isBuiltin"
          data-field-query
        >
          <a-select
            v-model:value="searchForm.isBuiltin"
            allow-clear
            :options="booleanOptions"
            :placeholder="$t('listFilter.all')"
            style="width: 120px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.birthday')"
          data-field="birthday"
          data-field-query
        >
          <HistoryRangePicker
            v-model:value="birthdayRange"
            :show-time="false"
            value-format="YYYY-MM-DD"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_role.fields.level')"
          data-field="level"
          data-field-query
        >
          <a-select
            v-model:value="searchForm.level"
            mode="multiple"
            allow-clear
            :max-tag-count="2"
            :options="
              levelDictOptions.map((item) => ({ label: item.label, value: Number(item.value) }))
            "
            :placeholder="$t('listFilter.all')"
            style="min-width: 180px"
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
      <ListCreateButton v-access:code="'gencheck:admin-role:add'" @click="handleAdd">{{
        $t('common.create')
      }}</ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="gencheck:admin-role:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="gencheck:admin-role:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="gencheck:admin-role"
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      disable-export
      :data-source="dataSource"
      :loading="loading"
      :pagination="{ ...pagination, showSizeChanger: true }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'gencheck:admin-role:edit'"
            :checked="record.status === 1"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'edit',
              access: 'gencheck:admin-role:edit',
              label: $t('common.edit'),
              run: () => handleEdit(record),
            },
            {
              key: 'delete',
              access: 'gencheck:admin-role:delete',
              label: $t('common.delete'),
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>
    <EditModal v-model:open="editOpen" :record-id="editRecordId" @success="loadData" />
  </BusinessDataView>
</template>
