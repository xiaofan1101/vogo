<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { CmsApi } from '#/api/cms/cms';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  createCmsArticleApi,
  deleteCmsArticleApi,
  getCmsArticleListApi,
  setCmsArticleStatusApi,
  updateCmsArticleApi,
} from '#/api/cms/cms';
import BusinessDataView from '#/components/business-data-view.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import ManualOrderInput from '#/components/manual-order-input.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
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
import { createManualOrderColumn } from '#/utils/manual-order-column';

import { publicationActions } from '../publication-actions';

defineOptions({ name: 'CmsArticle' });
const { hasAccessByCodes } = useAccess();

const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('cmsArticle', extraFilterFields.value),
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
const dataSource = ref<CmsApi.ArticleItem[]>([]);
const listTotal = useListTotal();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ keyword: '', status: undefined as number | undefined });
const form = reactive<CmsApi.ArticleEditParams>({
  content: '',
  status: 0,
  title: '',
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'title',
    ellipsis: true,
    title: $t('cms.common.title'),
    width: 260,
  },
  {
    // 文章和文档同表，这里只列文章。
    customRender: () => $t('cms.article.article'),
    dataIndex: 'type',
    title: $t('cms.common.type'),
    width: 120,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'publishedAt',
    title: $t('cms.article.publishedAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('cms.common.status'), width: LIST_WIDTH.status },
  createManualOrderColumn(),
  ...createAuditColumns(),
  createActionColumn(3),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchAction,
  allSelected,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<CmsApi.ArticleItem>({
  deleteRequest: deleteCmsArticleApi,
  onSuccess: loadData,
});
const canPublish = computed(() => hasAccessByCodes(['cms:article:edit']));
const batchActions = computed(() =>
  publicationActions(canPublish.value, allSelected, (status) =>
    handleBatchAction((ids) => setCmsArticleStatusApi(ids, status)),
  ),
);

async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      keyword: applied.value.searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.searchForm.status,
    };
    const data = await getCmsArticleListApi(listParams);
    if (!isCurrent()) return;
    setListExport('article', listParams, data);

    dataSource.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getCmsArticleListApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

function resetForm() {
  Object.assign(form, {
    content: '',
    cover: '',
    id: undefined,
    seoDescription: '',
    seoKeywords: '',
    seoTitle: '',
    slug: '',
    sort: undefined,
    status: 0,
    summary: '',
    title: '',
  });
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: CmsApi.ArticleItem) {
  Object.assign(form, {
    content: record.content,
    cover: record.cover,
    id: record.id,
    seoDescription: record.seoDescription,
    seoKeywords: record.seoKeywords,
    seoTitle: record.seoTitle,
    slug: record.slug,
    sort: record.sort,
    status: record.status,
    summary: record.summary,
    title: record.title,
  });
  editOpen.value = true;
}

async function handleSave() {
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = form;
    await (recordId
      ? updateCmsArticleApi({ ...writeFields, id: recordId })
      : createCmsArticleApi(writeFields));
    message.success($t('cms.common.operationSucceeded'));
    editOpen.value = false;
    await refresh();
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
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('cms.common.operationSucceeded'));
      await loadData();
    },
  });
}

async function handlePublish(record: CmsApi.ArticleItem) {
  await setCmsArticleStatusApi([record.id], record.status === 1 ? 2 : 1);
  message.success($t('cms.common.operationSucceeded'));
  await refresh();
}

function handleTableChange(pag: TablePaginationConfig) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  loadData();
}

onMounted(loadData);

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
useFieldAccess('cms:article');
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('cms.article.title')"
    resource="cms:article"
    @restored="loadData"
    @open-deleted="clearBatchSelection"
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
      <ListCreateButton @click="handleAdd">{{ $t('cms.article.add') }}</ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        delete-access-code="cms:article:delete"
        :busy="loading"
        :actions="batchActions"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
      />
    </template>
    <a-table
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        showTotal: listTotal.text,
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
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            { key: 'handleEdit', label: $t('common.edit'), run: () => handleEdit(record) },
            {
              key: 'handlePublish',
              label: record.status === 1 ? $t('cms.article.offline') : $t('cms.article.publish'),
              visible: Boolean(canPublish),
              run: () => handlePublish(record),
            },
            {
              key: 'handleDelete',
              label: $t('common.delete'),
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>

    <FormDrawer
      v-model:open="editOpen"
      :confirm-loading="saving"
      :title="$t('cms.article.article')"
      @ok="handleSave"
      icon="lucide:file-pen-line"
    >
      <a-form :model="form" layout="vertical">
        <FormSection>
          <a-form-item :label="$t('cms.common.title')" required data-field="title">
            <a-input v-model:value="form.title" />
          </a-form-item>
          <a-form-item label="Slug" data-field="slug">
            <a-input v-model:value="form.slug" :placeholder="$t('cms.article.slugHint')" />
          </a-form-item>
          <a-form-item class="field-wide" :label="$t('cms.article.summary')" data-field="summary">
            <a-textarea v-model:value="form.summary" :rows="2" />
          </a-form-item>
          <a-form-item class="field-wide" :label="$t('cms.article.body')" data-field="content">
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
          <ManualOrderInput v-model:value="form.sort" />
        </FormSection>
      </a-form>
    </FormDrawer>
  </BusinessDataView>
</template>
