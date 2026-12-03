<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { renderSafeMarkdown } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  type CmsDocumentApi,
  deleteCmsDocumentApi,
  deleteCmsDocumentCategoryApi,
  getCmsDocumentCategoryListApi,
  getCmsDocumentListApi,
  saveCmsDocumentApi,
  saveCmsDocumentCategoryApi,
  setCmsDocumentCategoryStatusApi,
  setCmsDocumentStatusApi,
} from '#/api/cms/document';
import BusinessDataView from '#/components/business-data-view.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

defineOptions({ name: 'CmsDocumentCenter' });

const loading = ref(false);
const saving = ref(false);
const categoryOpen = ref(false);
const documentOpen = ref(false);
const categories = ref<CmsDocumentApi.CategoryItem[]>([]);
const documents = ref<CmsDocumentApi.DocumentItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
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
  sort: 0,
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
  sort: 0,
  status: 0,
  summary: '',
  title: '',
});
const previewHtml = computed(() => renderSafeMarkdown(documentForm.content));
const { hasAccessByCodes } = useAccess();
// 发布、下线和修改已发布的文档都要求“发布文档”权限：没有权限时状态不可改，已发布的文档不能编辑。
const canPublish = computed(() => hasAccessByCodes(['cms:doc:publish']));
const categoryColumns = computed(() => [
  { dataIndex: 'name', title: $t('operations.docs.categoryName'), width: 220 },
  { dataIndex: 'slug', title: $t('operations.docs.slug'), width: 180 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: 100 },
  { dataIndex: 'sort', title: $t('operations.common.sort'), width: 80 },
  ...createAuditColumns(),
  { key: 'action', title: $t('operations.common.actions'), width: 160 },
]);
const documentColumns = computed(() => [
  { dataIndex: 'title', title: $t('operations.docs.documentTitle'), width: 260 },
  { dataIndex: 'categoryName', title: $t('operations.docs.category'), width: 180 },
  { dataIndex: 'slug', title: $t('operations.docs.slug'), width: 180 },
  { dataIndex: 'publishedAt', title: $t('operations.docs.publishedAt'), width: 180 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: 100 },
  { dataIndex: 'sort', title: $t('operations.common.sort'), width: 80 },
  ...createAuditColumns(),
  { key: 'action', title: $t('operations.common.actions'), width: 260 },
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
  handleBatchDelete: handleDocumentBatchDelete,
  loadingAction: documentBatchLoadingAction,
  rowSelection: documentBatchRowSelection,
  selectedRowKeys: documentBatchSelectedRowKeys,
} = useTableBatchSelection<CmsDocumentApi.DocumentItem>({
  deleteRequest: deleteCmsDocumentApi,
  onSuccess: loadData,
});

async function loadData() {
  loading.value = true;
  try {
    const [categoryData, documentData] = await Promise.all([
      getCmsDocumentCategoryListApi({ page: 1, pageSize: 100, status: -1 }),
      getCmsDocumentListApi({ ...search, page: pagination.current, pageSize: pagination.pageSize }),
    ]);
    categories.value = categoryData.items;
    documents.value = documentData.items;
    pagination.total = documentData.total;
  } finally {
    loading.value = false;
  }
}

function editCategory(record?: CmsDocumentApi.CategoryItem) {
  Object.assign(
    categoryForm,
    record
      ? { ...record }
      : { id: undefined, name: '', pid: '0', remark: '', slug: '', sort: 0, status: 1 },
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
    await saveCmsDocumentCategoryApi(categoryForm);
    categoryOpen.value = false;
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
          sort: 0,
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
    await saveCmsDocumentApi(documentForm);
    message.success($t('operations.common.operationSuccess'));
    documentOpen.value = false;
    await loadData();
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
      await loadData();
    },
  });
}
async function changeStatus(record: CmsDocumentApi.DocumentItem, status: number) {
  await setCmsDocumentStatusApi(record.id, status);
  await loadData();
}
function statusLabel(status: number) {
  return status === 1
    ? $t('operations.docs.published')
    : status === 2
      ? $t('operations.common.disabled')
      : $t('operations.docs.draft');
}

onMounted(loadData);

function handleDataViewChange() {
  clearCategoryBatchSelection();
  clearDocumentBatchSelection();
  pagination.current = 1;
  void loadData();
}

useFieldAccess('cms:doc');
</script>

<template>
  <BusinessDataView
    :title="$t('operations.docs.title')"
    resource="cms:doc"
    :resources="['cms:doc', 'cms:doc-category']"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <div v-access:code="'cms:doc:list'" class="px-5 py-4">
      <a-row :gutter="[16, 16]">
        <a-col :xs="24" :xl="8">
          <a-card :title="$t('operations.docs.categories')">
            <ListPageToolbar class="mb-4">
              <template #actions>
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
                <a-button
                  v-access:code="'cms:doc:add'"
                  size="small"
                  type="primary"
                  @click="editCategory()"
                >
                  {{ $t('operations.common.add') }}
                </a-button>
              </template>
            </ListPageToolbar>
            <a-table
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
                <template v-else-if="column.key === 'action'">
                  <a-space>
                    <a-button
                      v-access:code="'cms:doc:edit'"
                      size="small"
                      type="link"
                      @click="editCategory(record)"
                    >
                      {{ $t('operations.common.edit') }}
</a-button><a-button
                      v-access:code="'cms:doc:delete'"
                      danger
                      size="small"
                      type="link"
                      @click="removeCategory(record)"
                    >
                      {{ $t('operations.common.delete') }}
                    </a-button>
                  </a-space>
                </template>
              </template>
            </a-table>
          </a-card>
        </a-col>
        <a-col :xs="24" :xl="16">
          <a-card :title="$t('operations.docs.title')">
            <ListPageToolbar class="mb-4">
              <template #search>
                <a-space wrap>
                  <a-input
                    v-model:value="search.keyword"
                    :placeholder="$t('operations.common.keyword')"
                    allow-clear
                  /><a-select
                    v-model:value="search.categoryId"
                    :placeholder="$t('operations.docs.category')"
                    allow-clear
                    style="width: 160px"
                  >
                    <a-select-option v-for="item in categories" :key="item.id" :value="item.id">
                      {{ item.name }}
                    </a-select-option>
</a-select><a-select
                    v-model:value="search.status"
                    :placeholder="$t('operations.common.status')"
                    allow-clear
                    style="width: 130px"
                  >
                    <a-select-option :value="0">{{ $t('operations.docs.draft') }}</a-select-option><a-select-option :value="1">
                      {{ $t('operations.docs.published') }}
</a-select-option><a-select-option :value="2">
                      {{ $t('operations.common.disabled') }}
                    </a-select-option>
</a-select><a-button
                    @click="
                      pagination.current = 1;
                      loadData();
                    "
                  >
                    {{ $t('operations.common.search') }}
                  </a-button>
                </a-space>
              </template>
              <template #actions>
                <TableBatchActions
                  allow-delete
                  delete-access-code="cms:doc:delete"
                  :loading-action="documentBatchLoadingAction"
                  :selected-count="documentBatchSelectedRowKeys.length"
                  @clear="clearDocumentBatchSelection"
                  @delete="handleDocumentBatchDelete"
                />
                <a-button v-access:code="'cms:doc:add'" type="primary" @click="editDocument()">
                  {{ $t('operations.docs.addDocument') }}
                </a-button>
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
                (page: any) => {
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
                  <a-space wrap>
                    <a-button
                      v-if="record.status !== 1 || canPublish"
                      v-access:code="'cms:doc:edit'"
                      size="small"
                      type="link"
                      @click="editDocument(record)"
                    >
                      {{ $t('operations.common.edit') }}
</a-button><a-dropdown v-access:code="'cms:doc:publish'">
                      <a-button size="small" type="link">
                        {{ $t('operations.docs.changeStatus') }}
</a-button><template #overlay>
                        <a-menu>
                          <a-menu-item @click="changeStatus(record, 0)">
                            {{ $t('operations.docs.draft') }}
</a-menu-item><a-menu-item @click="changeStatus(record, 1)">
                            {{ $t('operations.docs.published') }}
</a-menu-item><a-menu-item @click="changeStatus(record, 2)">
                            {{ $t('operations.common.disabled') }}
                          </a-menu-item>
                        </a-menu>
                      </template>
</a-dropdown><a-button
                      v-access:code="'cms:doc:delete'"
                      danger
                      size="small"
                      type="link"
                      @click="removeDocument(record)"
                    >
                      {{ $t('operations.common.delete') }}
                    </a-button>
                  </a-space>
                </template>
              </template>
            </a-table>
          </a-card>
        </a-col>
      </a-row>
      <a-modal
        v-model:open="categoryOpen"
        :confirm-loading="saving"
        :title="
          categoryForm.id ? $t('operations.docs.editCategory') : $t('operations.docs.addCategory')
        "
        @ok="saveCategory"
      >
        <a-form :label-col="{ span: 6 }">
          <a-form-item :label="$t('operations.docs.parentCategory')">
            <a-select v-model:value="categoryForm.pid">
              <a-select-option value="0">{{ $t('operations.docs.rootCategory') }}</a-select-option><a-select-option
                v-for="item in categories.filter((candidate) => candidate.id !== categoryForm.id)"
                :key="item.id"
                :value="item.id"
              >
                {{ item.name }}
              </a-select-option>
            </a-select>
</a-form-item><a-form-item :label="$t('operations.docs.categoryName')" required>
            <a-input v-model:value="categoryForm.name" />
</a-form-item><a-form-item :label="$t('operations.docs.slug')">
            <a-input v-model:value="categoryForm.slug" />
</a-form-item><a-form-item :label="$t('operations.common.sort')">
            <a-input-number v-model:value="categoryForm.sort" />
</a-form-item><a-form-item :label="$t('operations.common.status')">
            <a-select v-model:value="categoryForm.status">
              <a-select-option :value="1">{{ $t('operations.common.enabled') }}</a-select-option><a-select-option :value="2">
                {{ $t('operations.common.disabled') }}
              </a-select-option>
            </a-select>
</a-form-item><a-form-item :label="$t('operations.common.remark')">
            <a-textarea v-model:value="categoryForm.remark" />
          </a-form-item>
        </a-form>
      </a-modal>
      <a-modal
        v-model:open="documentOpen"
        :confirm-loading="saving"
        :title="
          documentForm.id ? $t('operations.docs.editDocument') : $t('operations.docs.addDocument')
        "
        :width="1100"
        @ok="saveDocument"
      >
        <a-form layout="vertical">
          <a-row :gutter="16">
            <a-col :sm="12" :xs="24">
              <a-form-item :label="$t('operations.docs.documentTitle')" required>
                <a-input v-model:value="documentForm.title" />
              </a-form-item>
</a-col><a-col :sm="6" :xs="12">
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
</a-col><a-col :sm="6" :xs="12">
              <a-form-item :label="$t('operations.common.status')">
                <a-select v-model:value="documentForm.status" :disabled="!canPublish">
                  <a-select-option :value="0">{{ $t('operations.docs.draft') }}</a-select-option><a-select-option :value="1">
                    {{ $t('operations.docs.published') }}
</a-select-option><a-select-option :value="2">
                    {{ $t('operations.common.disabled') }}
                  </a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
</a-row><a-form-item :label="$t('operations.docs.slug')">
            <a-input v-model:value="documentForm.slug" />
</a-form-item><a-form-item :label="$t('operations.docs.summary')">
            <a-textarea v-model:value="documentForm.summary" :rows="2" />
</a-form-item><a-row :gutter="16">
            <a-col :sm="12" :xs="24">
              <a-form-item :label="$t('operations.docs.markdown')">
                <a-textarea v-model:value="documentForm.content" :rows="20" />
              </a-form-item>
</a-col><a-col :sm="12" :xs="24">
              <a-form-item :label="$t('operations.common.preview')">
                <article
                  class="prose h-[480px] max-w-none overflow-auto rounded border p-4"
                  v-html="previewHtml"
                ></article>
              </a-form-item>
            </a-col>
</a-row><a-collapse>
            <a-collapse-panel key="seo" :header="$t('operations.docs.seo')">
              <a-form-item :label="$t('operations.docs.seoTitle')">
                <a-input v-model:value="documentForm.seoTitle" />
</a-form-item><a-form-item :label="$t('operations.docs.seoKeywords')">
                <a-input v-model:value="documentForm.seoKeywords" />
</a-form-item><a-form-item :label="$t('operations.docs.seoDescription')">
                <a-textarea v-model:value="documentForm.seoDescription" />
              </a-form-item>
            </a-collapse-panel>
          </a-collapse>
        </a-form>
      </a-modal>
    </div>
  </BusinessDataView>
</template>
