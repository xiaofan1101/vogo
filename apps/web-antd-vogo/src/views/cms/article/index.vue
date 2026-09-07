<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  type CmsApi,
  deleteCmsArticleApi,
  editCmsArticleApi,
  getCmsArticleListApi,
  setCmsArticleStatusApi,
} from '#/api/cms/cms';
import { getCmsCategoryListApi } from '#/api/cms/cms';
import BusinessDataView from '#/components/business-data-view.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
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

defineOptions({ name: 'CmsArticle' });
const { hasAccessByCodes } = useAccess();
const categoryOptions = ref<{ label: string; value: string }[]>([]);
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('cmsArticle', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(
  () =>
    [
      {
        key: 'categoryId',
        label: $t('listFilter.category'),
        kind: 'select',
        options: categoryOptions.value,
      },
      { key: 'type', label: $t('listFilter.type') },
      {
        key: 'createdFrom',
        toKey: 'createdTo',
        label: $t('listFilter.createdRange'),
        kind: 'date-range',
      },
    ].filter(
      (field) => field.key !== 'categoryId' || hasAccessByCodes(['cms:category:list']),
    ) as ListFilterField[],
);

const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<CmsApi.ArticleItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ keyword: '', status: undefined as number | undefined });
const form = reactive<CmsApi.ArticleEditParams>({
  content: '',
  status: 0,
  title: '',
  type: 'article',
});

const columns = computed(() => [
  { dataIndex: 'title', title: $t('cms.common.title'), width: 260 },
  { dataIndex: 'type', title: $t('cms.common.type'), width: 120 },
  { dataIndex: 'publishedAt', title: $t('cms.article.publishedAt'), width: 180 },
  { dataIndex: 'status', title: $t('cms.common.status'), width: 100 },
  { dataIndex: 'sort', title: $t('cms.common.sort'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('cms.common.actions'), width: 190 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<CmsApi.ArticleItem>({
  deleteRequest: deleteCmsArticleApi,
  onSuccess: loadData,
});

async function loadData() {
  loading.value = true;
  try {
    const data = await getCmsArticleListApi({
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

function resetForm() {
  Object.assign(form, {
    categoryId: 0,
    content: '',
    cover: '',
    id: undefined,
    seoDescription: '',
    seoKeywords: '',
    seoTitle: '',
    slug: '',
    sort: 0,
    status: 0,
    summary: '',
    title: '',
    type: 'article',
  });
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: CmsApi.ArticleItem) {
  Object.assign(form, record);
  editOpen.value = true;
}

async function handleSave() {
  saving.value = true;
  try {
    await editCmsArticleApi(form);
    message.success($t('cms.common.operationSucceeded'));
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function handleDelete(record: CmsApi.ArticleItem) {
  Modal.confirm({
    content: $t('cms.article.deleteConfirm', { title: record.title }),
    title: $t('cms.common.confirmDelete'),
    async onOk() {
      await deleteCmsArticleApi([record.id]);
      message.success($t('cms.common.operationSucceeded'));
      await loadData();
    },
  });
}

async function handlePublish(record: CmsApi.ArticleItem) {
  await setCmsArticleStatusApi(record.id, record.status === 1 ? 2 : 1);
  message.success($t('cms.common.operationSucceeded'));
  await loadData();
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
async function loadCategoryOptions() {
  if (!hasAccessByCodes(['cms:category:list'])) return;
  const options: { label: string; value: string }[] = [];
  for (let page = 1; ; page++) {
    const data = await getCmsCategoryListApi({ page, pageSize: 100 });
    options.push(...data.items.map((item) => ({ label: item.name, value: item.id })));
    if (options.length >= data.total || data.items.length === 0) break;
  }
  categoryOptions.value = options;
}
onMounted(() => {
  void loadCategoryOptions();
});

useFieldAccess('cms:article');
</script>

<template>
  <BusinessDataView
    :title="$t('cms.article.title')"
    resource="cms:article"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleListSearch">
        <a-form-item :label="$t('cms.common.keyword')" data-field="keyword" data-field-query>
          <a-input
            v-model:value="searchForm.keyword"
            allow-clear
            :placeholder="$t('cms.article.titleOrSummary')"
          />
        </a-form-item>
        <a-form-item :label="$t('cms.common.status')" data-field="status" data-field-query>
          <a-select v-model:value="searchForm.status" allow-clear style="width: 120px">
            <a-select-option :value="0">{{ $t('cms.status.draft') }}</a-select-option>
            <a-select-option :value="1">{{ $t('cms.status.published') }}</a-select-option>
            <a-select-option :value="2">{{ $t('cms.status.offline') }}</a-select-option>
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
        delete-access-code="cms:article:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
      />
      <a-button type="primary" @click="handleAdd">{{ $t('cms.article.add') }}</a-button>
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
            <a-tag
              :color="record.status === 1 ? 'green' : record.status === 2 ? 'orange' : 'default'"
            >
              {{
                record.status === 1
                  ? $t('cms.status.published')
                  : record.status === 2
                    ? $t('cms.status.offline')
                    : $t('cms.status.draft')
              }}
            </a-tag>
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleEdit(record)">
              {{ $t('common.edit') }}
            </a-button>
            <a-button size="small" type="link" @click="handlePublish(record)">
              {{ record.status === 1 ? $t('cms.article.offline') : $t('cms.article.publish') }}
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
        :title="$t('cms.article.article')"
        width="760px"
        @ok="handleSave"
      >
        <a-form :model="form" layout="vertical">
          <a-form-item :label="$t('cms.common.title')" required data-field="title">
            <a-input v-model:value="form.title" />
          </a-form-item>
          <a-form-item label="Slug" data-field="slug">
            <a-input v-model:value="form.slug" :placeholder="$t('cms.article.slugHint')" />
          </a-form-item>
          <a-form-item :label="$t('cms.article.summary')" data-field="summary">
            <a-textarea v-model:value="form.summary" :rows="2" />
          </a-form-item>
          <a-form-item :label="$t('cms.article.body')" data-field="content">
            <a-textarea v-model:value="form.content" :rows="8" />
          </a-form-item>
          <a-form-item :label="$t('cms.article.cover')" data-field="cover">
            <a-input v-model:value="form.cover" />
          </a-form-item>
          <a-form-item :label="$t('cms.common.status')" data-field="status">
            <a-radio-group v-model:value="form.status">
              <a-radio :value="0">{{ $t('cms.status.draft') }}</a-radio>
              <a-radio :value="1">{{ $t('cms.article.publish') }}</a-radio>
              <a-radio :value="2">{{ $t('cms.article.offline') }}</a-radio>
            </a-radio-group>
          </a-form-item>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
