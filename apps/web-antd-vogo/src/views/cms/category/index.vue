<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type CmsApi,
  deleteCmsCategoryApi,
  editCmsCategoryApi,
  getCmsCategoryListApi,
  setCmsCategoryStatusApi,
} from '#/api/cms/cms';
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

defineOptions({ name: 'CmsCategory' });
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('cmsCategory', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'type', label: $t('listFilter.type') },
  {
    key: 'status',
    label: $t('listFilter.status'),
    kind: 'select',
    options: [
      { label: $t('listFilter.enabled'), value: 1 },
      { label: $t('listFilter.disabled'), value: 2 },
    ],
  },
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<CmsApi.CategoryItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ keyword: '' });
const form = reactive<CmsApi.CategoryEditParams>({
  name: '',
  sort: 0,
  status: 1,
  type: 'article',
});
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<CmsApi.CategoryItem>({
  deleteRequest: deleteCmsCategoryApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setCmsCategoryStatusApi(ids, enabled ? 1 : 2),
});

const columns = computed(() => [
  { dataIndex: 'name', title: $t('cms.category.name'), width: 220 },
  { dataIndex: 'slug', title: 'Slug', width: 180 },
  { dataIndex: 'type', title: $t('cms.common.type'), width: 120 },
  { dataIndex: 'status', title: $t('cms.common.status'), width: 100 },
  { dataIndex: 'sort', title: $t('cms.common.sort'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('cms.common.actions'), width: 150 },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getCmsCategoryListApi({
      ...buildListFilterParams(extraFilters),
      keyword: searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

async function handleStatusChange(record: CmsApi.CategoryItem, checked: boolean) {
  await setCmsCategoryStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('cms.common.operationSucceeded'));
}

function resetForm() {
  Object.assign(form, {
    id: undefined,
    name: '',
    pid: 0,
    remark: '',
    slug: '',
    sort: 0,
    status: 1,
    type: 'article',
  });
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: CmsApi.CategoryItem) {
  Object.assign(form, record);
  editOpen.value = true;
}

async function handleSave() {
  saving.value = true;
  try {
    await editCmsCategoryApi(form);
    message.success($t('cms.common.operationSucceeded'));
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function handleDelete(record: CmsApi.CategoryItem) {
  Modal.confirm({
    content: $t('cms.category.deleteConfirm', { name: record.name }),
    title: $t('cms.common.confirmDelete'),
    async onOk() {
      await deleteCmsCategoryApi([record.id]);
      message.success($t('cms.common.operationSucceeded'));
      await loadData();
    },
  });
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

onMounted(loadData);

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

useFieldAccess('cms:category');
</script>

<template>
  <BusinessDataView
    :title="$t('cms.category.title')"
    resource="cms:category"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleListSearch">
        <a-form-item :label="$t('cms.common.keyword')" data-field="keyword" data-field-query>
          <a-input
            v-model:value="searchForm.keyword"
            allow-clear
            :placeholder="$t('cms.category.nameOrSlug')"
          />
        </a-form-item>
        <a-form-item>
          <ListMoreFilters
            v-model="extraFilters"
            :fields="completeFilterFields"
            @search="handleListSearch"
          />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleListSearch">{{ $t('common.search') }}</a-button><a-button class="ml-2" @click="handleListReset">{{ $t('listFilter.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="cms:category:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="cms:category:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
      <a-button type="primary" @click="handleAdd">{{ $t('cms.category.add') }}</a-button>
    </template>
    <div class="px-5 pb-5">
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
        }"
        :row-selection="batchRowSelection"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-access:code="'cms:category:edit'"
              :checked="record.status === 1"
              :request="(checked: boolean) => handleStatusChange(record, checked)"
            />
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleEdit(record)">
              {{ $t('common.edit') }}
            </a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              {{ $t('common.delete') }}
            </a-button>
          </template>
        </template>
      </a-table>

      <a-modal
        v-model:open="editOpen"
        :confirm-loading="saving"
        :title="$t('cms.category.title')"
        @ok="handleSave"
      >
        <a-form :model="form" layout="vertical">
          <a-form-item :label="$t('cms.category.name')" required data-field="name">
            <a-input v-model:value="form.name" />
          </a-form-item>
          <a-form-item label="Slug" data-field="slug">
            <a-input v-model:value="form.slug" :placeholder="$t('cms.category.slugHint')" />
          </a-form-item>
          <a-form-item :label="$t('cms.common.type')" data-field="type">
            <a-input v-model:value="form.type" />
          </a-form-item>
          <a-form-item :label="$t('cms.common.sort')" data-field="sort">
            <a-input-number v-model:value="form.sort" class="w-full" />
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
