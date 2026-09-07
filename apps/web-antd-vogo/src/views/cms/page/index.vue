<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type CmsApi,
  deleteCmsPageApi,
  editCmsPageApi,
  getCmsPageListApi,
  setCmsPageStatusApi,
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

defineOptions({ name: 'CmsPage' });
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('cmsPage', extraFilterFields.value),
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
const editOpen = ref(false);
const dataSource = ref<CmsApi.PageItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ keyword: '', status: -1 });
const form = reactive<CmsApi.PageEditParams>({ status: 1, title: '' });
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<CmsApi.PageItem>({
  deleteRequest: deleteCmsPageApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setCmsPageStatusApi(ids, enabled ? 1 : 2),
});

const columns = computed(() => [
  { dataIndex: 'title', title: $t('cms.common.title'), width: 220 },
  { dataIndex: 'slug', title: $t('cms.page.slug'), width: 180 },
  { dataIndex: 'seoTitle', title: $t('cms.page.seoTitle'), width: 260 },
  { dataIndex: 'status', title: $t('cms.common.status'), width: 100 },
  { dataIndex: 'sort', title: $t('cms.common.sort'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('cms.common.actions'), width: 150 },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getCmsPageListApi({
      ...buildListFilterParams(extraFilters),
      keyword: searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

async function handleStatusChange(record: CmsApi.PageItem, checked: boolean) {
  await setCmsPageStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('cms.common.operationSucceeded'));
}

function resetForm() {
  Object.assign(form, {
    id: undefined,
    remark: '',
    seoDescription: '',
    seoKeywords: '',
    seoTitle: '',
    slug: '',
    sort: 0,
    status: 1,
    title: '',
  });
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: CmsApi.PageItem) {
  Object.assign(form, record);
  editOpen.value = true;
}

async function handleSave() {
  if (!form.title.trim()) {
    message.warning($t('cms.page.titleRequired'));
    return;
  }
  saving.value = true;
  try {
    await editCmsPageApi(form);
    message.success($t('cms.common.operationSucceeded'));
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function handleDelete(record: CmsApi.PageItem) {
  Modal.confirm({
    content: $t('cms.page.deleteConfirm', { title: record.title }),
    title: $t('cms.common.confirmDelete'),
    async onOk() {
      await deleteCmsPageApi([record.id]);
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

useFieldAccess('cms:page');
</script>

<template>
  <BusinessDataView
    :title="$t('cms.page.title')"
    resource="cms:page"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleListSearch">
        <a-form-item :label="$t('cms.common.keyword')" data-field="keyword" data-field-query>
          <a-input
            v-model:value="searchForm.keyword"
            allow-clear
            :placeholder="$t('cms.page.titleOrSlug')"
          />
        </a-form-item>
        <a-form-item :label="$t('cms.common.status')" data-field="status" data-field-query>
          <a-select v-model:value="searchForm.status" style="width: 120px">
            <a-select-option :value="-1">{{ $t('cms.common.all') }}</a-select-option>
            <a-select-option :value="1">{{ $t('cms.status.active') }}</a-select-option>
            <a-select-option :value="2">{{ $t('common.disabled') }}</a-select-option>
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
          <a-button type="primary" @click="handleListSearch">{{ $t('common.search') }}</a-button><a-button class="ml-2" @click="handleListReset">{{ $t('listFilter.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="cms:page:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="cms:page:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
      <a-button type="primary" @click="handleAdd">{{ $t('cms.page.add') }}</a-button>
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
              v-access:code="'cms:page:edit'"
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
        :title="$t('cms.page.title')"
        width="720px"
        @ok="handleSave"
      >
        <a-form :model="form" layout="vertical">
          <a-form-item :label="$t('cms.common.title')" required data-field="title">
            <a-input v-model:value="form.title" />
          </a-form-item>
          <a-form-item :label="$t('cms.page.slug')" data-field="slug">
            <a-input v-model:value="form.slug" :placeholder="$t('cms.page.slugHint')" />
          </a-form-item>
          <div class="grid grid-cols-2 gap-4">
            <a-form-item :label="$t('cms.common.status')" data-field="status">
              <a-select v-model:value="form.status">
                <a-select-option :value="1">{{ $t('cms.status.active') }}</a-select-option>
                <a-select-option :value="2">{{ $t('common.disabled') }}</a-select-option>
              </a-select>
            </a-form-item>
            <a-form-item :label="$t('cms.common.sort')" data-field="sort">
              <a-input-number v-model:value="form.sort" class="w-full" />
            </a-form-item>
          </div>
          <a-form-item :label="$t('cms.page.seoTitle')" data-field="seoTitle">
            <a-input v-model:value="form.seoTitle" />
          </a-form-item>
          <a-form-item :label="$t('cms.page.seoKeywords')" data-field="seoKeywords">
            <a-input v-model:value="form.seoKeywords" />
          </a-form-item>
          <a-form-item :label="$t('cms.page.seoDescription')" data-field="seoDescription">
            <a-textarea v-model:value="form.seoDescription" :rows="3" />
          </a-form-item>
          <a-form-item :label="$t('cms.page.remark')" data-field="remark">
            <a-textarea v-model:value="form.remark" :rows="2" />
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
