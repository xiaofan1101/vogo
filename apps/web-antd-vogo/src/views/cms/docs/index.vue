<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { CmsDocumentApi } from '#/api/cms/document';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { SafeMarkdownBody } from '@vben/common-ui';

import { message, Modal } from 'ant-design-vue';

import {
  createCmsDocumentApi,
  createCmsDocumentCategoryApi,
  deleteCmsDocumentApi,
  deleteCmsDocumentCategoryApi,
  getCmsDocumentCategoryListApi,
  getCmsDocumentListApi,
  setCmsDocumentCategoryStatusApi,
  setCmsDocumentStatusApi,
  updateCmsDocumentApi,
  updateCmsDocumentCategoryApi,
} from '#/api/cms/document';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import ManualOrderInput from '#/components/manual-order-input.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListSorting } from '#/composables/use-list-sorting';
import { useListTotal } from '#/composables/use-list-total';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { createManualOrderColumn } from '#/utils/manual-order-column';

import { publicationActions } from '../publication-actions';

defineOptions({ name: 'CmsDocument' });
const { listExport, setListExport } = useListExport();
const loading = ref(false);
const saving = ref(false);
const categoryOpen = ref(false);
const documentOpen = ref(false);
const categories = ref<CmsDocumentApi.CategoryItem[]>([]);
const documents = ref<CmsDocumentApi.DocumentItem[]>([]);
const listTotal = useListTotal();
const pagination = reactive({
  current: 1,
  pageSize: 20,
  showTotal: listTotal.text,
  total: 0,
});
const search = reactive({
  categoryId: undefined as string | undefined,
  keyword: '',
  status: undefined as number | undefined,
});
const categoryForm = reactive({
  id: undefined as string | undefined,
  name: '',
  pid: '0',
  remark: '',
  slug: '',
  sort: undefined as number | undefined,
  status: 1,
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
const categoryColumns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('operations.docs.categoryName'),
    width: LIST_WIDTH.name,
  },
  { dataIndex: 'slug', ellipsis: true, title: $t('operations.docs.slug'), width: 180 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
  createManualOrderColumn(),
  ...createAuditColumns(),
  createActionColumn(2),
]);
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
  clearSelection: clearCategoryBatchSelection,
  handleBatchDelete: handleCategoryBatchDelete,
  handleBatchStatus: handleCategoryBatchStatus,
  loadingAction: categoryBatchLoadingAction,
  rowSelection: categoryBatchRowSelection,
  selectedRowKeys: categoryBatchSelectedRowKeys,
} = useTableBatchSelection<CmsDocumentApi.CategoryItem>({
  deleteRequest: deleteCmsDocumentCategoryApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setCmsDocumentCategoryStatusApi(ids, enabled ? 1 : 2),
});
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

const sorting = useListSorting(loadData);
async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      ...applied.value,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const [categoryData, documentData] = await Promise.all([
      getCmsDocumentCategoryListApi({ ...sorting.params, page: 1, pageSize: 100, status: -1 }),
      getCmsDocumentListApi(listParams),
    ]);
    if (!sortRequest.accept()) return;
    setListExport('document', listParams, documentData);

    categories.value = categoryData.items;
    documents.value = documentData.items;
    pagination.total = documentData.total;
    listTotal.update(documentData, (options) =>
      getCmsDocumentListApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

function editCategory(record?: CmsDocumentApi.CategoryItem) {
  Object.assign(
    categoryForm,
    record
      ? { ...record }
      : {
          id: undefined,
          name: '',
          pid: '0',
          remark: '',
          slug: '',
          sort: undefined as number | undefined,
          status: 1,
        },
  );
  categoryOpen.value = true;
}
async function saveCategory() {
  if (!categoryForm.name.trim()) {
    message.warning($t('operations.common.completeRequired'));
    return;
  }
  saving.value = true;
  try {
    const { id: recordId, ...writeFields } = categoryForm;
    await (recordId
      ? updateCmsDocumentCategoryApi({ ...writeFields, id: recordId })
      : createCmsDocumentCategoryApi(writeFields));
    categoryOpen.value = false;
    clearCategoryBatchSelection();
    await loadData();
  } finally {
    saving.value = false;
  }
}
function removeCategory(record: CmsDocumentApi.CategoryItem) {
  Modal.confirm({
    title: $t('operations.common.confirm'),
    content: $t('operations.docs.deleteCategoryConfirm', { name: record.name }),
    async onOk() {
      await deleteCmsDocumentCategoryApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearCategoryBatchSelection();
      await loadData();
    },
  });
}

async function changeCategoryStatus(record: CmsDocumentApi.CategoryItem, checked: boolean) {
  await setCmsDocumentCategoryStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('operations.common.operationSuccess'));
}

function editDocument(record?: CmsDocumentApi.DocumentItem) {
  Object.assign(
    documentForm,
    record
      ? { ...record }
      : {
          categoryId: undefined,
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
  refresh,
  search: handleDocumentSearch,
} = useListQuery({
  filters: () => search,
  load: loadData,
  pagination,
  clearSelection: clearDocumentBatchSelection,
});

function handleDocumentReset() {
  search.categoryId = undefined;
  search.keyword = '';
  search.status = undefined;
  handleDocumentSearch();
}

onMounted(loadData);

function handleDataViewChange() {
  sorting.reset(true);
  listExport.value = undefined;
  clearCategoryBatchSelection();
  clearDocumentBatchSelection();
  pagination.current = 1;
  void loadData();
}

useFieldAccess('cms:doc');
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('operations.docs.title')"
    resource="cms:doc"
    :resources="['cms:doc', 'cms:doc-category']"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <div v-access:code="'cms:doc:list'">
      <div class="docs-layout">
        <aside class="docs-categories">
          <!-- 左栏窄，标题和新增放一行，批量操作单独一行，避免按钮折行后顺序错乱。 -->
          <div class="mb-3 flex h-8 items-center justify-between gap-2">
            <strong>{{ $t('operations.docs.categories') }}</strong>
            <a-button v-access:code="'cms:doc:add'" type="primary" @click="editCategory()">
              {{ $t('operations.common.add') }}
            </a-button>
          </div>
          <div class="mb-4 flex flex-wrap items-center gap-2">
            <TableBatchActions
              allow-delete
              allow-status
              delete-access-code="cms:doc:delete"
              :loading-action="categoryBatchLoadingAction"
              :selected-count="categoryBatchSelectedRowKeys.length"
              status-access-code="cms:doc:edit"
              @clear="clearCategoryBatchSelection"
              @delete="handleCategoryBatchDelete"
              @disable="handleCategoryBatchStatus(false)"
              @enable="handleCategoryBatchStatus(true)"
            />
          </div>
          <a-table
            :sorting="sorting"
            sort-resource="docCategory"
            :scroll="{ x: 'max-content' }"
            :columns="categoryColumns"
            :data-source="categories"
            :loading="loading"
            :pagination="false"
            :row-selection="categoryBatchRowSelection"
            row-key="id"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'status'">
                <TableStatusSwitch
                  v-access:code="'cms:doc:edit'"
                  :checked="record.status === 1"
                  :request="(checked: boolean) => changeCategoryStatus(record, checked)"
                />
              </template>
              <TableRowActions
                v-else-if="column.key === 'action'"
                :items="[
                  {
                    key: 'editCategory',
                    label: $t('operations.common.edit'),
                    access: 'cms:doc:edit',
                    run: () => editCategory(record),
                  },
                  {
                    key: 'removeCategory',
                    label: $t('operations.common.delete'),
                    access: 'cms:doc:delete',
                    danger: true,
                    run: () => removeCategory(record),
                  },
                ]"
              />
            </template>
          </a-table>
        </aside>
        <section class="docs-documents">
          <ListPageToolbar class="mb-4">
            <template #search>
              <a-form layout="inline" @submit.prevent="handleDocumentSearch">
                <a-form-item :label="$t('listFilter.keyword')">
                  <a-input v-model:value="search.keyword" allow-clear />
                </a-form-item>
                <a-form-item :label="$t('operations.docs.category')">
                  <a-select
                    v-model:value="search.categoryId"
                    allow-clear
                    :placeholder="$t('listFilter.all')"
                    style="width: 160px"
                  >
                    <a-select-option v-for="item in categories" :key="item.id" :value="item.id">
                      {{ item.name }}
                    </a-select-option>
                  </a-select>
                </a-form-item>
                <a-form-item :label="$t('listFilter.status')">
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
                    @refresh="refresh"
                  />
                </a-form-item>
              </a-form>
            </template>
            <template #actions>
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
            :scroll="{ x: 'max-content' }"
            :columns="documentColumns"
            :data-source="documents"
            :loading="loading"
            :pagination="pagination"
            :row-selection="documentBatchRowSelection"
            row-key="id"
            @change="
              (page: TablePaginationConfig) => {
                pagination.current = page.current || 1;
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
                  <a-dropdown v-access:code="'cms:doc:publish'">
                    <a-button size="small" type="link">
                      {{ $t('operations.docs.changeStatus') }}
                    </a-button>
                    <template #overlay>
                      <a-menu>
                        <a-menu-item
                          :disabled="record.status === 0"
                          @click="changeStatus(record, 0)"
                        >
                          {{ $t('operations.docs.draft') }}
                        </a-menu-item>
                        <a-menu-item
                          :disabled="record.status === 1"
                          @click="changeStatus(record, 1)"
                        >
                          {{ $t('operations.docs.published') }}
                        </a-menu-item>
                        <a-menu-item
                          :disabled="record.status !== 1"
                          @click="changeStatus(record, 2)"
                        >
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
        </section>
      </div>
      <FormDrawer
        v-model:open="categoryOpen"
        :confirm-loading="saving"
        :title="
          categoryForm.id ? $t('operations.docs.editCategory') : $t('operations.docs.addCategory')
        "
        @ok="saveCategory"
        icon="lucide:folder-tree"
      >
        <a-form layout="vertical">
          <FormSection>
            <a-form-item :label="$t('operations.docs.parentCategory')">
              <a-select v-model:value="categoryForm.pid">
                <a-select-option value="0">{{
                  $t('operations.docs.rootCategory')
                }}</a-select-option>
                <a-select-option
                  v-for="item in categories.filter((candidate) => candidate.id !== categoryForm.id)"
                  :key="item.id"
                  :value="item.id"
                >
                  {{ item.name }}
                </a-select-option>
              </a-select>
            </a-form-item>
            <a-form-item :label="$t('operations.docs.categoryName')" required>
              <a-input v-model:value="categoryForm.name" />
            </a-form-item>
            <a-form-item :label="$t('operations.docs.slug')">
              <a-input v-model:value="categoryForm.slug" />
            </a-form-item>
            <ManualOrderInput v-model:value="categoryForm.sort" />
            <a-form-item :label="$t('operations.common.status')">
              <DictSelect
                v-model:value="categoryForm.status"
                type="sys_common_status"
                value-type="number"
              />
            </a-form-item>
            <a-form-item class="field-wide" :label="$t('operations.common.remark')">
              <a-textarea v-model:value="categoryForm.remark" />
            </a-form-item>
          </FormSection>
        </a-form>
      </FormDrawer>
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
              <a-form-item :label="$t('operations.docs.category')" required>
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
    </div>
  </BusinessDataView>
</template>

<style scoped>
.docs-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 2fr);
  gap: 24px;
}

.docs-categories {
  min-width: 0;
  padding-inline-end: 24px;
  border-inline-end: 1px solid var(--ant-color-border-secondary);
}

.docs-documents {
  min-width: 0;
}

@media (max-width: 1200px) {
  .docs-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .docs-categories {
    padding-inline-end: 0;
    padding-bottom: 24px;
    border-inline-end: 0;
    border-bottom: 1px solid var(--ant-color-border-secondary);
  }
}
</style>
