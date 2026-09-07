<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type CmsApi,
  deleteCmsBlockApi,
  editCmsBlockApi,
  getCmsBlockListApi,
  getCmsPageListApi,
  setCmsBlockStatusApi,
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

defineOptions({ name: 'CmsBlock' });
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('cmsBlock', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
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
const dataSource = ref<CmsApi.BlockItem[]>([]);
const pages = ref<CmsApi.PageItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ keyword: '', pageSlug: 'home' });
const form = reactive<CmsApi.BlockEditParams>({
  code: '',
  pageSlug: 'home',
  status: 1,
  title: '',
});
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<CmsApi.BlockItem>({
  deleteRequest: deleteCmsBlockApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setCmsBlockStatusApi(ids, enabled ? 1 : 2),
});

const columns = computed(() => [
  { dataIndex: 'pageSlug', title: $t('cms.block.page'), width: 120 },
  { dataIndex: 'code', title: $t('cms.block.code'), width: 160 },
  { dataIndex: 'title', title: $t('cms.common.title'), width: 220 },
  { dataIndex: 'subtitle', title: $t('cms.block.subtitle'), width: 260 },
  { dataIndex: 'status', title: $t('cms.common.status'), width: 100 },
  { dataIndex: 'sort', title: $t('cms.common.sort'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('cms.common.actions'), width: 150 },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getCmsBlockListApi({
      ...buildListFilterParams(extraFilters),
      keyword: searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      pageSlug: searchForm.pageSlug || undefined,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

async function loadPages() {
  const data = await getCmsPageListApi({ page: 1, pageSize: 100 });
  pages.value = data.items;
  if (!searchForm.pageSlug && data.items[0]) searchForm.pageSlug = data.items[0].slug;
}

async function handleStatusChange(record: CmsApi.BlockItem, checked: boolean) {
  await setCmsBlockStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('cms.common.operationSucceeded'));
}

function resetForm() {
  Object.assign(form, {
    code: '',
    content: '',
    id: undefined,
    image: '',
    linkUrl: '',
    pageSlug: 'home',
    sort: 0,
    status: 1,
    subtitle: '',
    title: '',
  });
}

function handleAdd() {
  resetForm();
  if (pages.value[0]) form.pageSlug = pages.value[0].slug;
  editOpen.value = true;
}

function handleEdit(record: CmsApi.BlockItem) {
  Object.assign(form, record);
  editOpen.value = true;
}

async function handleSave() {
  saving.value = true;
  try {
    await editCmsBlockApi(form);
    message.success($t('cms.common.operationSucceeded'));
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function handleDelete(record: CmsApi.BlockItem) {
  Modal.confirm({
    content: $t('cms.block.deleteConfirm', { title: record.title }),
    title: $t('cms.common.confirmDelete'),
    async onOk() {
      await deleteCmsBlockApi([record.id]);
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

onMounted(async () => {
  await loadPages();
  await loadData();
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

useFieldAccess('cms:block');
</script>

<template>
  <BusinessDataView
    :title="$t('cms.block.title')"
    resource="cms:block"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleListSearch">
        <a-form-item :label="$t('cms.block.page')" data-field="pageSlug" data-field-query>
          <a-select v-model:value="searchForm.pageSlug" allow-clear style="width: 180px">
            <a-select-option v-for="page in pages" :key="page.id" :value="page.slug">
              {{ page.title }} ({{ page.slug }})
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('cms.common.keyword')" data-field="keyword" data-field-query>
          <a-input
            v-model:value="searchForm.keyword"
            allow-clear
            :placeholder="$t('cms.block.titleOrCode')"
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
        delete-access-code="cms:block:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="cms:block:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
      <a-button type="primary" @click="handleAdd">{{ $t('cms.block.add') }}</a-button>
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
              v-access:code="'cms:block:edit'"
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
        :title="$t('cms.block.title')"
        width="720px"
        @ok="handleSave"
      >
        <a-form :model="form" layout="vertical">
          <a-form-item :label="$t('cms.block.page')" data-field="pageSlug">
            <a-select v-model:value="form.pageSlug">
              <a-select-option v-for="page in pages" :key="page.id" :value="page.slug">
                {{ page.title }} ({{ page.slug }})
              </a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('cms.block.code')" required data-field="code">
            <a-input v-model:value="form.code" />
          </a-form-item>
          <a-form-item :label="$t('cms.common.title')" required data-field="title">
            <a-input v-model:value="form.title" />
          </a-form-item>
          <a-form-item :label="$t('cms.block.subtitle')" data-field="subtitle">
            <a-input v-model:value="form.subtitle" />
          </a-form-item>
          <a-form-item :label="$t('cms.block.content')" data-field="content">
            <a-textarea v-model:value="form.content" :rows="4" />
          </a-form-item>
          <a-form-item :label="$t('cms.block.image')" data-field="image">
            <a-input v-model:value="form.image" />
          </a-form-item>
          <a-form-item :label="$t('cms.block.link')" data-field="linkUrl">
            <a-input v-model:value="form.linkUrl" />
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
