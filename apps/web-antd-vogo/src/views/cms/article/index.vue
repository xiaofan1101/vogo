<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type CmsApi,
  deleteCmsArticleApi,
  editCmsArticleApi,
  getCmsArticleListApi,
  setCmsArticleStatusApi,
} from '#/api/cms/cms';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

defineOptions({ name: 'CmsArticle' });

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
</script>

<template>
  <BusinessDataView resource="cms:article" @restored="loadData" @change="handleDataViewChange">
    <div class="p-4">
      <a-card class="mb-4">
        <a-form layout="inline">
          <a-form-item :label="$t('cms.common.keyword')">
            <a-input
              v-model:value="searchForm.keyword"
              allow-clear
              :placeholder="$t('cms.article.titleOrSummary')"
            />
          </a-form-item>
          <a-form-item :label="$t('cms.common.status')">
            <a-select v-model:value="searchForm.status" allow-clear style="width: 120px">
              <a-select-option :value="0">{{ $t('cms.status.draft') }}</a-select-option>
              <a-select-option :value="1">{{ $t('cms.status.published') }}</a-select-option>
              <a-select-option :value="2">{{ $t('cms.status.offline') }}</a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item>
            <a-button type="primary" @click="loadData">{{ $t('common.search') }}</a-button>
          </a-form-item>
        </a-form>
      </a-card>
      <a-card>
        <div class="mb-4 flex items-center justify-between">
          <span class="text-lg font-medium">{{ $t('cms.article.title') }}</span>
          <a-button type="primary" @click="handleAdd">{{ $t('cms.article.add') }}</a-button>
        </div>
        <TableBatchActions
          allow-delete
          delete-access-code="cms:article:delete"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
        />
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
      </a-card>

      <a-modal
        v-model:open="editOpen"
        :confirm-loading="saving"
        :title="$t('cms.article.article')"
        width="760px"
        @ok="handleSave"
      >
        <a-form :model="form" layout="vertical">
          <a-form-item :label="$t('cms.common.title')" required>
            <a-input v-model:value="form.title" />
          </a-form-item>
          <a-form-item label="Slug">
            <a-input v-model:value="form.slug" :placeholder="$t('cms.article.slugHint')" />
          </a-form-item>
          <a-form-item :label="$t('cms.article.summary')">
            <a-textarea v-model:value="form.summary" :rows="2" />
          </a-form-item>
          <a-form-item :label="$t('cms.article.body')">
            <a-textarea v-model:value="form.content" :rows="8" />
          </a-form-item>
          <a-form-item :label="$t('cms.article.cover')">
            <a-input v-model:value="form.cover" />
          </a-form-item>
          <a-form-item :label="$t('cms.common.status')">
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
