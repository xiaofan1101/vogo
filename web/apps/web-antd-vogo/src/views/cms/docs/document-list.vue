<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { CmsDocumentApi } from '#/api/cms/document';

import { computed, reactive, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { SafeMarkdownBody } from '@vben/common-ui';

import { message, Modal } from 'ant-design-vue';

import {
  createCmsDocumentApi,
  deleteCmsDocumentApi,
  getCmsDocumentListApi,
  setCmsDocumentStatusApi,
  updateCmsDocumentApi,
} from '#/api/cms/document';
import FormDrawer from '#/components/form-drawer.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import ManualOrderInput from '#/components/manual-order-input.vue';
import { provideTableExport } from '#/components/resizable-table/table-export';
import TableExportButton from '#/components/resizable-table/table-export-button.vue';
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
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { createManualOrderColumn } from '#/utils/manual-order-column';

import { publicationActions } from '../publication-actions';

defineOptions({ name: 'CmsDocumentList' });

const props = defineProps<{
  categories: CmsDocumentApi.CategoryItem[];
  categoryId?: string;
}>();
const emit = defineEmits<{ refreshCategories: [] }>();
const documentTable = ref<{ scrollToTop: () => void }>();
const tableExport = provideTableExport();
const { listExport, setListExport } = useListExport();
const loading = ref(false);
const saving = ref(false);
const documentOpen = ref(false);
const documents = ref<CmsDocumentApi.DocumentItem[]>([]);
const listTotal = useListTotal();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  showTotal: listTotal.text,
  total: 0,
});
const search = reactive({
  keyword: '',
  status: undefined as number | undefined,
});
const documentForm = reactive({
  categoryId: undefined as string | undefined,
  content: '',
  id: undefined as string | undefined,
  seoDescription: '',
  seoKeywords: '',
  seoTitle: '',
  slug: '',
  sort: undefined as number | undefined,
  status: 0,
  summary: '',
  title: '',
});
const { hasAccessByCodes } = useAccess();
// 发布、下线和修改已发布的文档都要求“发布文档”权限：没有权限时状态不可改，已发布的文档不能编辑。
const canPublish = computed(() => hasAccessByCodes(['cms:doc:publish']));
const documentColumns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'title',
    ellipsis: true,
    title: $t('operations.docs.documentTitle'),
    width: 260,
  },
  { dataIndex: 'categoryName', ellipsis: true, title: $t('operations.docs.category'), width: 180 },
  { dataIndex: 'slug', ellipsis: true, title: $t('operations.docs.slug'), width: 180 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'publishedAt',
    title: $t('operations.docs.publishedAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
  createManualOrderColumn(),
  ...createAuditColumns(),
  createActionColumn(3),
]);
const {
  clearSelection: clearDocumentBatchSelection,
  handleBatchAction,
  allSelected,
  handleBatchDelete: handleDocumentBatchDelete,
  loadingAction: documentBatchLoadingAction,
  rowSelection: documentBatchRowSelection,
  selectedRowKeys: documentBatchSelectedRowKeys,
} = useTableBatchSelection<CmsDocumentApi.DocumentItem>({
  deleteRequest: deleteCmsDocumentApi,
  onSuccess: loadData,
});
const batchActions = computed(() =>
  publicationActions(canPublish.value, allSelected, (status) =>
    handleBatchAction((ids) => setCmsDocumentStatusApi(ids, status)),
  ),
);

async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const listParams = {
      ...applied.value,
      categoryId: props.categoryId,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getCmsDocumentListApi(listParams);
    if (!isCurrent()) return;
    setListExport('document', listParams, data, ['categoryId']);
    documents.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getCmsDocumentListApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

function editDocument(record?: CmsDocumentApi.DocumentItem) {
  Object.assign(
    documentForm,
    record
      ? { ...record }
      : {
          categoryId: props.categories.find(
            (item) => item.id === props.categoryId && item.status === 1,
          )?.id,
          content: '',
          id: undefined,
          seoDescription: '',
          seoKeywords: '',
          seoTitle: '',
          slug: '',
          sort: undefined as number | undefined,
          status: 0,
          summary: '',
          title: '',
        },
  );
  documentOpen.value = true;
}
async function saveDocument() {
  if (!documentForm.categoryId || !documentForm.title.trim()) {
    message.warning($t('operations.common.completeRequired'));
    return;
  }
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = documentForm;
    await (recordId
      ? updateCmsDocumentApi({ ...writeFields, id: recordId })
      : createCmsDocumentApi(writeFields));
    message.success($t('operations.common.operationSuccess'));
    documentOpen.value = false;
    await refresh();
  } finally {
    saving.value = false;
  }
}
function removeDocument(record: CmsDocumentApi.DocumentItem) {
  Modal.confirm({
    title: $t('operations.common.confirm'),
    content: $t('operations.docs.deleteDocumentConfirm', { title: record.title }),
    async onOk() {
      await deleteCmsDocumentApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearDocumentBatchSelection();
      await loadData();
    },
  });
}
async function changeStatus(record: CmsDocumentApi.DocumentItem, status: number) {
  await setCmsDocumentStatusApi([record.id], status);
  await refresh();
}
function statusLabel(status: number) {
  if (status === 1) return $t('operations.docs.published');
  if (status === 2) return $t('operations.common.disabled');
  return $t('operations.docs.draft');
}

const {
  applied,
  beginRequest,
  refresh,
  search: handleDocumentSearch,
} = useListQuery({
  filters: () => search,
  load: loadData,
  pagination,
  clearSelection: clearDocumentBatchSelection,
});

function handleDocumentReset() {
  search.keyword = '';
  search.status = undefined;
  handleDocumentSearch();
}

function refreshPage() {
  emit('refreshCategories');
  return refresh();
}

// 分类是列表范围，切换时保留已提交的检索条件，未提交的输入仍是草稿。
watch(
  () => props.categoryId,
  () => {
    documentTable.value?.scrollToTop();
    pagination.current = 1;
    pagination.total = 0;
    listTotal.cancel();
    listExport.value = undefined;
    documents.value = [];
    void refresh();
  },
  { immediate: true },
);

defineExpose({ clearSelection: clearDocumentBatchSelection, refresh });
useFieldAccess('cms:doc');
</script>

<template>
  <ListPageToolbar class="mb-4">
    <template #search>
      <a-form layout="inline" @submit.prevent="handleDocumentSearch">
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input v-model:value="search.keyword" allow-clear />
        </a-form-item>
        <a-form-item :label="$t('listFilter.status')" data-field="status" data-field-query>
          <a-select
            v-model:value="search.status"
            allow-clear
            :placeholder="$t('listFilter.all')"
            style="width: 130px"
          >
            <a-select-option :value="0">{{ $t('operations.docs.draft') }}</a-select-option>
            <a-select-option :value="1">
              {{ $t('operations.docs.published') }}
            </a-select-option>
            <a-select-option :value="2">
              {{ $t('operations.common.disabled') }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <ListSearchActions
            :loading="loading"
            @reset="handleDocumentReset"
            @refresh="refreshPage"
          />
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <TableExportButton :registry="tableExport" :list-export="listExport" :disabled="loading" />
      <ListCreateButton v-access:code="'cms:doc:add'" @click="editDocument()">
        {{ $t('operations.docs.addDocument') }}
      </ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        delete-access-code="cms:doc:delete"
        :busy="loading"
        :actions="batchActions"
        :loading-action="documentBatchLoadingAction"
        :selected-count="documentBatchSelectedRowKeys.length"
        @clear="clearDocumentBatchSelection"
        @delete="handleDocumentBatchDelete"
      />
    </template>
  </ListPageToolbar>

  <a-table
    ref="documentTable"
    :scroll="{ x: 'max-content' }"
    :columns="documentColumns"
    :data-source="documents"
    :loading="loading"
    :pagination="pagination"
    :row-selection="documentBatchRowSelection"
    row-key="id"
    @change="
      (page: TablePaginationConfig) => {
        pagination.current = page.current ?? 1;
        pagination.pageSize = page.pageSize ?? pagination.pageSize;
        loadData();
      }
    "
  >
    <template #bodyCell="{ column, record }">
      <template v-if="column.dataIndex === 'status'">
        <a-tag :color="record.status === 1 ? 'green' : 'default'">
          {{ statusLabel(record.status) }}
        </a-tag>
      </template>
      <template v-else-if="column.key === 'action'">
        <TableRowActions>
          <a-button
            v-if="record.status !== 1 || canPublish"
            v-access:code="'cms:doc:edit'"
            size="small"
            type="link"
            @click="editDocument(record)"
          >
            {{ $t('operations.common.edit') }}
          </a-button>
          <a-dropdown v-if="canPublish">
            <a-button size="small" type="link">
              {{ $t('operations.docs.changeStatus') }}
            </a-button>
            <template #overlay>
              <a-menu>
                <a-menu-item :disabled="record.status === 0" @click="changeStatus(record, 0)">
                  {{ $t('operations.docs.draft') }}
                </a-menu-item>
                <a-menu-item :disabled="record.status === 1" @click="changeStatus(record, 1)">
                  {{ $t('operations.docs.published') }}
                </a-menu-item>
                <a-menu-item :disabled="record.status !== 1" @click="changeStatus(record, 2)">
                  {{ $t('operations.common.disabled') }}
                </a-menu-item>
              </a-menu>
            </template>
          </a-dropdown>
          <a-button
            v-access:code="'cms:doc:delete'"
            danger
            size="small"
            type="link"
            @click="removeDocument(record)"
          >
            {{ $t('operations.common.delete') }}
          </a-button>
        </TableRowActions>
      </template>
    </template>
  </a-table>
  <FormDrawer
    v-model:open="documentOpen"
    :confirm-loading="saving"
    :title="
      documentForm.id ? $t('operations.docs.editDocument') : $t('operations.docs.addDocument')
    "
    @ok="saveDocument"
    icon="lucide:book-open"
    width="min(1100px, 100vw)"
  >
    <a-form layout="vertical">
      <a-row :gutter="16">
        <a-col :sm="12" :xs="24">
          <a-form-item :label="$t('operations.docs.documentTitle')" required>
            <a-input v-model:value="documentForm.title" />
          </a-form-item>
        </a-col>
        <a-col :sm="6" :xs="12">
          <a-form-item :label="$t('operations.docs.category')" data-field="categoryId" required>
            <a-select v-model:value="documentForm.categoryId">
              <a-select-option
                v-for="item in categories.filter((category) => category.status === 1)"
                :key="item.id"
                :value="item.id"
              >
                {{ item.name }}
              </a-select-option>
            </a-select>
          </a-form-item>
        </a-col>
        <a-col :sm="6" :xs="12">
          <a-form-item :label="$t('operations.common.status')">
            <a-select v-model:value="documentForm.status" :disabled="!canPublish">
              <a-select-option :value="0">{{ $t('operations.docs.draft') }}</a-select-option>
              <a-select-option :value="1">
                {{ $t('operations.docs.published') }}
              </a-select-option>
              <a-select-option :value="2">
                {{ $t('operations.common.disabled') }}
              </a-select-option>
            </a-select>
          </a-form-item>
        </a-col>
      </a-row>
      <ManualOrderInput v-model:value="documentForm.sort" />
      <a-form-item :label="$t('operations.docs.slug')">
        <a-input v-model:value="documentForm.slug" />
      </a-form-item>
      <a-form-item :label="$t('operations.docs.summary')">
        <a-textarea v-model:value="documentForm.summary" :rows="2" />
      </a-form-item>
      <a-row :gutter="16">
        <a-col :sm="12" :xs="24">
          <a-form-item :label="$t('operations.docs.markdown')">
            <a-textarea v-model:value="documentForm.content" :rows="20" />
          </a-form-item>
        </a-col>
        <a-col :sm="12" :xs="24">
          <a-form-item :label="$t('operations.common.preview')">
            <article class="prose h-[480px] max-w-none overflow-auto rounded border p-4">
              <SafeMarkdownBody :content="documentForm.content" />
            </article>
          </a-form-item>
        </a-col>
      </a-row>
      <a-collapse>
        <a-collapse-panel key="seo" :header="$t('operations.docs.seo')">
          <a-form-item :label="$t('operations.docs.seoTitle')">
            <a-input v-model:value="documentForm.seoTitle" />
          </a-form-item>
          <a-form-item :label="$t('operations.docs.seoKeywords')">
            <a-input v-model:value="documentForm.seoKeywords" />
          </a-form-item>
          <a-form-item :label="$t('operations.docs.seoDescription')">
            <a-textarea v-model:value="documentForm.seoDescription" />
          </a-form-item>
        </a-collapse-panel>
      </a-collapse>
    </a-form>
  </FormDrawer>
</template>
