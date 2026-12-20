<!-- vogo:generated -->
<script lang="ts" setup>
import type { AdminDeptApi } from './api';

import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import ParentTreeSelect from '#/components/parent-tree-select.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useGeneratedTree } from '#/composables/use-generated-tree';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';

import { completeListFilterFields } from '../generated-list/complete-list-filter-fields';
import { deleteAdminDeptApi, getAdminDeptListApi } from './api';
import EditModal from './edit.vue';

// 与生成的菜单名一致：标签页缓存（keep-alive）按菜单名找页面组件。
defineOptions({ name: 'AdminDeptManagement' });

const loading = ref(false);
const { listExport, setListExport } = useListExport();
const tree = useGeneratedTree<AdminDeptApi.Item>((params) =>
  getAdminDeptListApi({ ...sorting.params, ...params }),
);
const dataSource = tree.rows;
const pagination = reactive({ current: 1, pageSize: 100, total: 0 });
const searchForm = ref<AdminDeptApi.ListParams>({});
// 「更多筛选」：创建时间区间，加上后端 listfilter/catalog.json 里 gencheck:admin-dept 一项的字段（ID、创建人、修改人、修改时间）。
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
  completeListFilterFields('gencheck:admin-dept', extraFilterFields.value),
);
// 回收站列表显示的列，与后端回收站资源的 Fields 一致（值按列名返回）。
const deletedFields = computed(() => [
  { key: 'name', title: $t('gencheck.generated.admin_dept.fields.name') },
]);
const editOpen = ref(false);
const editRecordId = ref<null | string>(null);

const columns = computed(() => [
  {
    dataIndex: 'id',
    title: $t('gencheck.generated.admin_dept.fields.id'),
    width: 200,
    fixed: 'left' as const,
    align: 'right' as const,
  },
  {
    dataIndex: 'pid',
    title: $t('gencheck.generated.admin_dept.fields.pid'),
    width: 200,
  },
  {
    dataIndex: 'name',
    title: $t('gencheck.generated.admin_dept.fields.name'),
    width: 220,
  },
  ...createAuditColumns(),
  createActionColumn(3),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<AdminDeptApi.Item>({
  deleteRequest: deleteAdminDeptApi,
  onSuccess: loadData,
});

const {
  applied,
  sorting,
  refresh,
  search: handleSearch,
} = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => {
    return {
      ...searchForm.value,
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
    const res = await getAdminDeptListApi(params);
    if (!request.accept()) return;
    const searching = Object.values(applied.value).some(
      (value) =>
        value !== undefined &&
        value !== null &&
        value !== '' &&
        value !== '{}' &&
        (!Array.isArray(value) || value.length > 0),
    );
    tree.reset(res.items, searching);
    pagination.total = res.total;
    setListExport('gen_admin_dept', params, { total: res.total, totalCapped: !searching });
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
  resetListFilters(extraFilters);
  handleSearch();
}

function handleAdd() {
  editRecordId.value = null;
  editOpen.value = true;
}

// 编辑弹窗按 id 取完整数据，不用列表行：列表行只有进列表的字段。
function handleEdit(record: AdminDeptApi.Item) {
  editRecordId.value = record.id;
  editOpen.value = true;
}

function handleDelete(record: AdminDeptApi.Item) {
  Modal.confirm({
    title: $t('ui.actionMessage.deleteConfirm', [$t('gencheck.generated.admin_dept.title')]),
    async onOk() {
      await deleteAdminDeptApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success(
        $t('ui.actionMessage.deleteSuccess', [$t('gencheck.generated.admin_dept.title')]),
      );
      await loadData();
    },
  });
}

onMounted(loadData);

// 字段权限：搜索项、表格列和编辑弹窗按角色对这个资源的字段设置隐藏或只读。
useFieldAccess('gencheck:admin-dept');
</script>

<template>
  <BusinessDataView
    :title="$t('gencheck.generated.admin_dept.title')"
    resource="gencheck:admin-dept"
    :fields="deletedFields"
    :list-export="listExport"
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item
          :label="$t('gencheck.generated.admin_dept.fields.pid')"
          data-field="pid"
          data-field-query
        >
          <ParentTreeSelect
            v-model:value="searchForm.treeParentId"
            :load="getAdminDeptListApi"
            title-key="name"
            :placeholder="$t('listFilter.all')"
            style="min-width: 180px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.admin_dept.fields.name')"
          data-field="name"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.admin_dept.fields.name')])
            "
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
      <ListCreateButton v-access:code="'gencheck:admin-dept:add'" @click="handleAdd">{{
        $t('common.create')
      }}</ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        delete-access-code="gencheck:admin-dept:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
      />
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="gencheck:admin-dept"
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      children-column-name="__children"
      :expanded-row-keys="tree.expanded.value"
      @expand="tree.expand"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{ ...pagination, showSizeChanger: true }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <span v-if="column.dataIndex === 'pid'" v-text="record.treeParentName"></span>
        <template v-if="column.dataIndex === 'name'">
          <span v-text="record.treePath || record.name"></span>
        </template>
        <a-button
          v-if="
            column.key === 'action' && record.__nextPage && tree.expanded.value.includes(record.id)
          "
          size="small"
          type="link"
          :loading="tree.loading.value.has(record.id)"
          @click="tree.more(record)"
          >{{ $t('common.more') }}</a-button
        >
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'edit',
              access: 'gencheck:admin-dept:edit',
              label: $t('common.edit'),
              run: () => handleEdit(record),
            },
            {
              key: 'delete',
              access: 'gencheck:admin-dept:delete',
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
