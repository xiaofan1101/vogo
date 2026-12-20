<script lang="ts" setup>
import type { CmsDocumentApi } from '#/api/cms/document';

import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';
import { formatDateTime } from '@vben/utils';

import { useElementSize } from '@vueuse/core';
import { message, Modal } from 'ant-design-vue';

import { antdDirection } from '#/adapter/antd-config';
import {
  createCmsDocumentCategoryApi,
  deleteCmsDocumentCategoryApi,
  getCmsDocumentCategoryListApi,
  setCmsDocumentCategoryStatusApi,
  updateCmsDocumentCategoryApi,
} from '#/api/cms/document';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import DictTag from '#/components/dict-tag.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ManualOrderInput from '#/components/manual-order-input.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListSorting } from '#/composables/use-list-sorting';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { formatAuditActor } from '#/utils/audit-columns';
import { labelValue } from '#/utils/list-text';

import DocumentList from './document-list.vue';

defineOptions({ name: 'CmsDocument' });

interface CategoryNode {
  id: string;
  name: string;
  pid?: string;
  children: CategoryNode[];
  status?: number;
  disableCheckbox?: boolean;
}

const ALL_DOCUMENTS = 'all-documents';
const { hasAccessByCodes } = useAccess();
const fields = useFieldAccess('cms:doc-category');
const canSetStatus = computed(() => hasAccessByCodes(['cms:doc:edit']) && fields.canEdit('status'));
const canFilter = computed(() => fields.canView('categoryId', 'cms:doc'));
const canBatch = computed(() => canSetStatus.value || hasAccessByCodes(['cms:doc:delete']));
const documentList = ref<InstanceType<typeof DocumentList>>();
const loading = ref(false);
const saving = ref(false);
const categoryOpen = ref(false);
const categories = ref<CmsDocumentApi.CategoryItem[]>([]);
const selectedId = ref(ALL_DOCUMENTS);
const selected = computed(() => categories.value.find((item) => item.id === selectedId.value));
const expandedKeys = ref<string[]>([ALL_DOCUMENTS]);
const treeViewport = ref<HTMLElement>();
const { height: treeHeight } = useElementSize(treeViewport);

function categoryName(item: CmsDocumentApi.CategoryItem) {
  return fields.canView('name') && item.name ? item.name : $t('operations.docs.category');
}

// 先建立全部节点再挂到上级。父子可能分在两页，上级不在数据范围内的分类从树的第一层进入。
const treeData = computed<[CategoryNode]>(() => {
  const root: CategoryNode = {
    id: ALL_DOCUMENTS,
    name: $t('operations.docs.allDocuments'),
    disableCheckbox: true,
    children: [],
  };
  const nodes = new Map<string, CategoryNode>();
  for (const item of categories.value) {
    const { id, pid, status } = item;
    nodes.set(id, { id, name: categoryName(item), pid, status, children: [] });
  }
  for (const node of nodes.values()) {
    const parent = nodes.get(node.pid ?? '0') ?? root;
    parent.children.push(node);
  }
  return [root];
});

const {
  clearSelection: clearCategoryBatchSelection,
  handleBatchDelete: handleCategoryBatchDelete,
  handleBatchStatus: handleCategoryBatchStatus,
  loadingAction: categoryBatchLoadingAction,
  selectedRowKeys,
} = useTableBatchSelection<CmsDocumentApi.CategoryItem>({
  deleteRequest: deleteCmsDocumentCategoryApi,
  onSuccess: loadCategories,
  statusRequest: (ids, enabled) => setCmsDocumentCategoryStatusApi(ids, enabled ? 1 : 2),
});

function checkCategories(value: string[] | { checked: string[] }) {
  if (loading.value || categoryBatchLoadingAction.value) return;
  selectedRowKeys.value = Array.isArray(value) ? value : value.checked;
}

function selectCategory(keys: string[]) {
  if (keys[0]) selectedId.value = keys[0];
}

const sorting = useListSorting(loadCategories);
const sortIcon = computed(() => {
  if (sorting.params.sortDirection === 'asc') return 'lucide:arrow-up-a-z';
  if (sorting.params.sortDirection === 'desc') return 'lucide:arrow-down-z-a';
  return 'lucide:arrow-up-down';
});
function sortBySlug() {
  const direction = sorting.params.sortDirection;
  if (direction === 'asc') return sorting.change('slug', 'descend');
  return sorting.change('slug', direction === 'desc' ? null : 'ascend');
}

const initialized = ref(false);
async function loadCategories() {
  const request = sorting.start();
  loading.value = true;
  try {
    const items = new Map<string, CmsDocumentApi.CategoryItem>();
    const pageSize = 100;
    for (let page = 1; ; page++) {
      const data = await getCmsDocumentCategoryListApi({
        ...sorting.params,
        page,
        pageSize,
        status: -1,
      });
      if (!request.current()) return;
      for (const item of data.items) items.set(item.id, item);
      if (page * pageSize >= data.total || data.items.length === 0) break;
    }
    if (!request.accept()) return;
    categories.value = [...items.values()];
    if (!initialized.value) {
      expandedKeys.value = [
        ALL_DOCUMENTS,
        ...treeData.value[0].children.filter((item) => item.children.length).map((item) => item.id),
      ];
      initialized.value = true;
    }
    if (!selected.value) selectedId.value = ALL_DOCUMENTS;
    selectedRowKeys.value = selectedRowKeys.value.filter((id) => items.has(String(id)));
  } finally {
    if (request.finish()) loading.value = false;
  }
}

const categoryForm = reactive({
  id: undefined as string | undefined,
  name: '',
  pid: '0',
  remark: '',
  slug: '',
  sort: undefined as number | undefined,
  status: 1,
});

function editCategory(record?: CmsDocumentApi.CategoryItem, pid = '0') {
  Object.assign(
    categoryForm,
    record
      ? { ...record }
      : {
          id: undefined,
          name: '',
          pid,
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
    await loadCategories();
    const parent = writeFields.pid === '0' ? ALL_DOCUMENTS : writeFields.pid;
    if (!expandedKeys.value.includes(parent)) expandedKeys.value = [...expandedKeys.value, parent];
    // 改名后右侧的文档行也要显示新的分类名称。
    if (recordId) await documentList.value?.refresh();
  } finally {
    saving.value = false;
  }
}
function removeCategory(record: CmsDocumentApi.CategoryItem) {
  Modal.confirm({
    title: $t('operations.common.confirm'),
    content: $t('operations.docs.deleteCategoryConfirm', { name: categoryName(record) }),
    async onOk() {
      await deleteCmsDocumentCategoryApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearCategoryBatchSelection();
      await loadCategories();
    },
  });
}

async function changeCategoryStatus(record: CmsDocumentApi.CategoryItem, checked: boolean) {
  await setCmsDocumentCategoryStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('operations.common.operationSuccess'));
}

function clearBatchSelections() {
  clearCategoryBatchSelection();
  documentList.value?.clearSelection();
}

function refreshAll() {
  return Promise.all([loadCategories(), documentList.value?.refresh()]);
}

onMounted(loadCategories);
// 使正在读取的分类页失效，卸载后不再继续请求下一页。
onBeforeUnmount(() => sorting.reset());
</script>

<template>
  <BusinessDataView
    fill
    :title="$t('operations.docs.title')"
    resource="cms:doc"
    :resources="['cms:doc', 'cms:doc-category']"
    @restored="refreshAll"
    @open-deleted="clearBatchSelections"
  >
    <div v-access:code="'cms:doc:list'" class="docs-layout list-page-split">
      <aside class="docs-categories">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <strong>{{ $t('operations.docs.categories') }}</strong>
          <div class="flex items-center gap-1">
            <a-button
              v-if="fields.canView('slug')"
              type="text"
              size="small"
              :title="labelValue($t('operations.common.sort'), $t('operations.docs.slug'))"
              :disabled="loading"
              @click="sortBySlug"
            >
              <template #icon>
                <IconifyIcon :icon="sortIcon" />
              </template>
            </a-button>
            <a-button
              v-access:code="'cms:doc:add'"
              type="primary"
              size="small"
              @click="editCategory()"
            >
              {{ $t('operations.common.add') }}
            </a-button>
          </div>
        </div>
        <a-config-provider v-if="canBatch" :direction="antdDirection" component-size="small">
          <TableBatchActions
            class="mb-3"
            allow-delete
            :allow-status="canSetStatus"
            delete-access-code="cms:doc:delete"
            :busy="loading"
            :loading-action="categoryBatchLoadingAction"
            :selected-count="selectedRowKeys.length"
            status-access-code="cms:doc:edit"
            @clear="clearCategoryBatchSelection"
            @delete="handleCategoryBatchDelete"
            @disable="handleCategoryBatchStatus(false)"
            @enable="handleCategoryBatchStatus(true)"
          />
        </a-config-provider>
        <div ref="treeViewport" class="docs-categories__body">
          <a-spin :spinning="loading" wrapper-class-name="h-full">
            <a-tree
              v-if="initialized"
              :height="treeHeight || undefined"
              :item-height="36"
              :checkable="canBatch"
              check-strictly
              :checked-keys="selectedRowKeys"
              @check="checkCategories"
              :selected-keys="[selectedId]"
              @select="selectCategory"
              v-model:expanded-keys="expandedKeys"
              :tree-data="treeData"
              :field-names="{ key: 'id', title: 'name', children: 'children' }"
              block-node
            >
              <template #title="node">
                <div class="flex min-h-8 min-w-0 items-center gap-1">
                  <span
                    class="truncate"
                    :class="{
                      'text-muted-foreground': fields.canView('status') && node.status === 2,
                    }"
                    :title="node.name"
                    >{{ node.name }}</span
                  >
                  <a-button
                    v-if="node.id !== ALL_DOCUMENTS"
                    v-access:code="'cms:doc:add'"
                    class="ms-auto"
                    type="text"
                    size="small"
                    :aria-label="$t('operations.docs.addChild')"
                    @click.stop="editCategory(undefined, node.id)"
                    >+</a-button
                  >
                </div>
              </template>
            </a-tree>
          </a-spin>
        </div>
      </aside>
      <section class="docs-documents">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div class="flex min-w-0 flex-wrap items-center gap-3">
            <h3 class="m-0 break-all text-base font-semibold">
              {{ selected ? categoryName(selected) : $t('operations.docs.allDocuments') }}
            </h3>
            <span
              v-if="selected && fields.canView('status')"
              class="inline-flex items-center gap-2"
            >
              {{ $t('operations.common.status') }}
              <TableStatusSwitch
                v-if="canSetStatus"
                :key="selected.id"
                :checked="selected.status === 1"
                :request="(checked: boolean) => changeCategoryStatus(selected!, checked)"
              />
              <DictTag v-else type="sys_common_status" :value="selected.status" />
            </span>
          </div>
          <a-space v-if="selected">
            <a-button v-access:code="'cms:doc:edit'" @click="editCategory(selected)">
              {{ $t('operations.common.edit') }}
            </a-button>
            <a-button v-access:code="'cms:doc:delete'" danger @click="removeCategory(selected)">
              {{ $t('operations.common.delete') }}
            </a-button>
          </a-space>
        </div>
        <div
          v-if="selected"
          class="mb-3 flex flex-wrap gap-x-5 gap-y-1 text-sm text-muted-foreground"
        >
          <span v-if="fields.canView('slug')" class="break-all">{{
            labelValue($t('operations.docs.slug'), selected.slug)
          }}</span>
          <span v-if="fields.canView('sort')">{{
            labelValue($t('operations.common.sort'), selected.sort)
          }}</span>
          <span v-if="fields.canView('createdByName')">{{
            labelValue(
              $t('operations.common.createdBy'),
              formatAuditActor(selected.createdBy, selected.createdByName),
            )
          }}</span>
          <span v-if="fields.canView('createdAt')">{{
            labelValue($t('operations.common.createdAt'), formatDateTime(selected.createdAt))
          }}</span>
          <span v-if="fields.canView('updatedByName')">{{
            labelValue(
              $t('operations.common.updatedBy'),
              formatAuditActor(selected.updatedBy, selected.updatedByName),
            )
          }}</span>
          <span v-if="fields.canView('updatedAt')">{{
            labelValue($t('operations.common.updatedAt'), formatDateTime(selected.updatedAt))
          }}</span>
        </div>
        <h4 v-if="selected && !canFilter" class="mb-3">{{ $t('operations.docs.allDocuments') }}</h4>
        <DocumentList
          ref="documentList"
          :categories="categories"
          :category-id="canFilter ? selected?.id : undefined"
          @refresh-categories="loadCategories"
        />
      </section>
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
                  {{ categoryName(item) }}
                </a-select-option>
              </a-select>
            </a-form-item>
            <a-form-item :label="$t('operations.docs.categoryName')" data-field="name" required>
              <a-input v-model:value="categoryForm.name" />
            </a-form-item>
            <a-form-item :label="$t('operations.docs.slug')" data-field="slug">
              <a-input v-model:value="categoryForm.slug" />
            </a-form-item>
            <ManualOrderInput v-model:value="categoryForm.sort" />
            <a-form-item :label="$t('operations.common.status')" data-field="status">
              <DictSelect
                v-model:value="categoryForm.status"
                type="sys_common_status"
                value-type="number"
              />
            </a-form-item>
            <a-form-item
              class="field-wide"
              :label="$t('operations.common.remark')"
              data-field="remark"
            >
              <a-textarea v-model:value="categoryForm.remark" />
            </a-form-item>
          </FormSection>
        </a-form>
      </FormDrawer>
    </div>
  </BusinessDataView>
</template>

<style scoped>
.docs-layout {
  display: grid;
  grid-template-columns: clamp(260px, 21vw, 320px) minmax(0, 1fr);
  gap: 24px;
}

.docs-categories,
.docs-documents {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}

.docs-categories {
  padding-inline-end: 20px;
  border-inline-end: 1px solid hsl(var(--border));
}

.docs-categories__body {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  overscroll-behavior: contain;
}

.docs-categories :deep(.ant-tree-node-content-wrapper),
.docs-categories :deep(.ant-tree-title) {
  min-width: 0;
}

.docs-categories :deep(.ant-tree-title) {
  display: block;
}

@media (width > 900px) {
  .docs-layout {
    flex: 1 0 var(--list-min-height);
    grid-template-rows: minmax(0, 1fr);
    height: 0;
  }

  .docs-documents {
    --list-min-height: 144px;

    overflow: auto;
    overscroll-behavior: contain;
  }
}

@media (width <= 900px) {
  .docs-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .docs-categories {
    height: 280px;
    padding-bottom: 16px;
    border-inline-end: 0;
    border-bottom: 1px solid hsl(var(--border));
  }
}
</style>
