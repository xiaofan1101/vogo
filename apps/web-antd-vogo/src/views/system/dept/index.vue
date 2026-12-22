<script lang="ts" setup>
import type { DeptApi } from '#/api/system/dept';
import type { ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref, shallowRef } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  deleteDeptApi,
  DEPT_PAGE_SIZE,
  getDeptListApi,
  setDeptStatusApi,
  sortDeptApi,
} from '#/api/system/dept';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import DictTag from '#/components/dict-tag.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import SiblingOrder from '#/components/sibling-order.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { LAZY_TREE_ROOT, LAZY_TREE_SEARCH, useLazyTree } from '#/composables/use-lazy-tree';
import { useListQuery } from '#/composables/use-list-query';
import { hasOrderFilters, useSiblingOrder } from '#/composables/use-sibling-order';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { formatAuditActor } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';
import { labelValue } from '#/utils/list-text';

import DeptEdit from './edit.vue';
import DepartmentEmployees from './employees.vue';

defineOptions({ name: 'DeptManagement' });
const { hasAccessByCodes } = useAccess();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() => completeListFilterFields('dept'));
const loading = ref(false);
const editOpen = ref(false);
const editRecord = ref<DeptApi.Item | undefined>();

const ALL_ORGANIZATIONS = 'all-organizations';
const UNASSIGNED_DEPARTMENT = 'unassigned-department';
const MORE_PREFIX = 'more-';
// 首次打开时顶层部门不多就展开它们，与一次读出整棵树时看到的第二层一致；顶层很多时只展开「全部组织」。
const AUTO_EXPAND_ROOT_LIMIT = 20;
const selectedKeys = ref<string[]>([ALL_ORGANIZATIONS]);
const expandedKeys = ref<string[]>([]);
const initialPid = ref('0');
let opened = false;
// 逐级展开时打开着的部门。搜索结果是平铺的、没有展开状态，清掉搜索后按这里恢复。
let browsing: string[] = [];
let showsSearch = false;
const canEdit = computed(() => hasAccessByCodes(['system:dept:edit']));
const canBatch = computed(() => canEdit.value || hasAccessByCodes(['system:dept:delete']));
const manual = (node: { identitySourceId?: string }) =>
  !node.identitySourceId || node.identitySourceId === '0';

const listSearch = reactive({ keyword: '', status: undefined as number | undefined });
// 搜索条件按后端分批查询：有条件时平铺列出匹配的部门和它们的上级路径，没有时按上级逐级展开。
const searchParams = computed<DeptApi.ListParams>(() => {
  const keyword = applied.value.listSearch.keyword.trim();
  const { status } = applied.value.listSearch;
  const { filters } = buildListFilterParams(applied.value.extraFilters);
  return {
    ...(keyword ? { keyword } : {}),
    ...(status ? { status } : {}),
    ...(typeof filters === 'string' ? { filters } : {}),
  };
});
const searching = computed(() => Object.keys(searchParams.value).length > 0);
const tree = useLazyTree<DeptApi.Item>(({ page, pageSize, pid }) => {
  if (pid === LAZY_TREE_SEARCH) return getDeptListApi({ ...searchParams.value, page, pageSize });
  return getDeptListApi({ page, pageSize, pid });
}, DEPT_PAGE_SIZE);

// 下级只在展开时才取，空部门按后端返回的 hasChildren 判断，不受搜索影响。
const manualLeaf = (item: DeptApi.Item) => manual(item) && !item.hasChildren;
const canDeleteSelection = computed(() =>
  selectedRowKeys.value.every((id) => {
    const item = tree.itemOf(String(id));
    return !!item && manualLeaf(item);
  }),
);
const { clearSelection, handleBatchDelete, handleBatchStatus, selectedRowKeys, loadingAction } =
  useTableBatchSelection<DeptApi.Item>({
    deleteRequest: deleteDeptApi,
    statusRequest: (ids, enabled) => setDeptStatusApi(ids, enabled ? 1 : 2),
    onSuccess: loadData,
  });
function checkDepartments(value: string[] | { checked: string[] }) {
  if (loadingAction.value || loading.value) return;
  selectedRowKeys.value = Array.isArray(value) ? value : value.checked;
}

interface TreeNode {
  children?: TreeNode[];
  disableCheckbox?: boolean;
  id: string;
  identitySourceId?: string;
  isLeaf?: boolean;
  more?: string;
  name: string;
  selectable?: boolean;
  treePath?: DeptApi.PathNode[];
}
function nodesOf(pid: string): TreeNode[] {
  const nodes: TreeNode[] = tree.children(pid).map((item) => ({
    ...item,
    disableCheckbox: !manual(item) || (!canEdit.value && !manualLeaf(item)),
    isLeaf: pid === LAZY_TREE_SEARCH || !item.hasChildren,
    children: tree.groups.value.has(item.id) ? nodesOf(item.id) : undefined,
  }));
  if (tree.hasMore(pid))
    nodes.push({
      disableCheckbox: true,
      id: `${MORE_PREFIX}${pid}`,
      isLeaf: true,
      more: pid,
      name: $t('common.more'),
      selectable: false,
    });
  return nodes;
}
const treeData = computed<TreeNode[]>(() => [
  {
    id: ALL_ORGANIZATIONS,
    disableCheckbox: true,
    name: $t('identity.organization.all'),
    children: [
      ...nodesOf(searching.value ? LAZY_TREE_SEARCH : LAZY_TREE_ROOT),
      {
        id: UNASSIGNED_DEPARTMENT,
        disableCheckbox: true,
        isLeaf: true,
        name: $t('identity.employees.unassigned'),
      },
    ],
  },
]);
const loadedKeys = computed(() => [ALL_ORGANIZATIONS, ...tree.groups.value.keys()]);
function loadChildren(node: { dataRef?: TreeNode }) {
  const id = node.dataRef?.id;
  if (!id || id === ALL_ORGANIZATIONS || id === UNASSIGNED_DEPARTMENT || node.dataRef?.more)
    return Promise.resolve();
  return tree.loadPage(id);
}
// 刷新时树先清空再逐级取回，这期间沿用刷新前的部门：详情不闪，员工列表也不会按「全部组织」多请求一次。
const beforeReload = shallowRef<DeptApi.Item>();
const selected = computed(() => {
  const key = selectedKeys.value[0] ?? '';
  const kept = beforeReload.value;
  return tree.itemOf(key) ?? (kept?.id === key ? kept : undefined);
});
const pathText = (node: TreeNode) => node.treePath?.map((item) => item.name).join(' / ') ?? '';

function addChild(node: TreeNode) {
  initialPid.value = node.id;
  editRecord.value = undefined;
  editOpen.value = true;
}

// 重新展开刷新前展开过的部门：逐层取下级，上一层取到后才能找到下一层。
async function reopen(ids: string[]) {
  let pending = ids;
  while (pending.length > 0) {
    const ready = pending.filter((id) => tree.itemOf(id)?.hasChildren);
    if (ready.length === 0) return;
    await Promise.all(ready.map((id) => tree.loadPage(id)));
    pending = pending.filter((id) => !ready.includes(id));
  }
}

async function loadData() {
  loading.value = true;
  if (!showsSearch)
    browsing = expandedKeys.value.filter(
      (id) => id !== ALL_ORGANIZATIONS && !id.startsWith(MORE_PREFIX),
    );
  showsSearch = searching.value;
  beforeReload.value = selected.value;
  try {
    tree.reset();
    await tree.loadPage(searching.value ? LAZY_TREE_SEARCH : LAZY_TREE_ROOT);
    let reopened: string[] = [];
    if (!searching.value) {
      const roots = tree.children(LAZY_TREE_ROOT);
      if (opened) reopened = browsing;
      else if (roots.length <= AUTO_EXPAND_ROOT_LIMIT)
        reopened = roots.filter((item) => item.hasChildren).map((item) => item.id);
      await reopen(reopened);
      opened = true;
    }
    expandedKeys.value = [ALL_ORGANIZATIONS, ...reopened.filter((id) => tree.groups.value.has(id))];
    const key = selectedKeys.value[0];
    if (key && key !== ALL_ORGANIZATIONS && key !== UNASSIGNED_DEPARTMENT && !tree.itemOf(key))
      selectedKeys.value = [];
  } finally {
    loading.value = false;
  }
}

function handleAdd() {
  initialPid.value = '0';
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: DeptApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: DeptApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteDepartmentArg0', { arg0: record.name }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteDeptApi([record.id]);
      clearSelection();
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function handleStatusChange(record: DeptApi.Item, checked: boolean) {
  await setDeptStatusApi([record.id], checked ? 1 : 2);
  message.success($t('system.texts.operationSuccessful'));
  await refresh();
}

function handleSuccess() {
  void refresh();
}

onMounted(() => {
  loadData();
});
// 搜索条件交给后端，查询和重置都要重新请求（search），不能只在本地筛选已取到的部门。
const {
  applied,
  refresh,
  search: handleListSearch,
} = useListQuery({
  filters: () => ({ listSearch, extraFilters }),
  load: loadData,
  clearSelection,
});
function handleListReset() {
  resetListFilters(extraFilters);
  Object.assign(listSearch, { keyword: '', status: undefined });
  handleListSearch();
}

// 同级部门全部取到（没有「更多」）才能调整顺序：排序要提交这一级的完整顺序。
const orderRows = computed(() => {
  function rows(pid: string): (DeptApi.Item & { children?: DeptApi.Item[] })[] {
    const complete = !tree.hasMore(pid);
    return tree.children(pid).map((item) => ({
      ...item,
      canReorder: complete && item.canReorder !== false,
      children: tree.groups.value.has(item.id) ? rows(item.id) : undefined,
    }));
  }
  return searching.value ? [] : rows(LAZY_TREE_ROOT);
});
const orderFields = useFieldAccess('system:dept');
const siblingOrder = useSiblingOrder(
  () => orderRows.value,
  () =>
    !loading.value &&
    canEdit.value &&
    orderFields.canEdit('sort') &&
    !hasOrderFilters(applied.value),
  sortDeptApi,
  loadData,
);
</script>

<template>
  <BusinessDataView
    fill
    :title="$t('system.texts.departmentManagement')"
    resource="system:dept"
    :fields="[{ key: 'name', title: $t('system.texts.departmentName') }]"
    @open-deleted="clearSelection"
    @restored="refresh"
  >
    <template v-if="canBatch" #batch>
      <TableBatchActions
        allow-delete
        delete-access-code="system:dept:delete"
        :delete-disabled="!canDeleteSelection"
        @delete="handleBatchDelete"
        allow-status
        status-access-code="system:dept:edit"
        :selected-count="selectedRowKeys.length"
        :loading-action="loadingAction"
        :busy="loading"
        @clear="clearSelection"
        @enable="handleBatchStatus(true)"
        @disable="handleBatchStatus(false)"
      />
    </template>
    <template #search>
      <a-form layout="inline" @submit.prevent="handleListSearch">
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input
            v-model:value="listSearch.keyword"
            :placeholder="$t('listFilter.deptKeyword')"
            allow-clear
            style="width: 280px"
          />
        </a-form-item>
        <a-form-item :label="$t('listFilter.status')">
          <DictSelect
            v-model:value="listSearch.status"
            :placeholder="$t('listFilter.all')"
            allow-clear
            style="width: 120px"
            type="sys_common_status"
            value-type="number"
          />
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
    <div class="organization-layout list-page-split">
      <aside class="organization-tree">
        <div class="mb-3 flex items-center justify-between">
          <strong>{{ $t('identity.departmentTree') }}</strong>
          <a-button
            v-access:code="'system:dept:add'"
            type="primary"
            size="small"
            @click="handleAdd"
          >
            {{ $t('system.texts.addDepartment') }}
          </a-button>
        </div>
        <a-spin :spinning="loading" wrapper-class-name="organization-tree__body">
          <a-tree
            :checkable="canBatch"
            check-strictly
            :checked-keys="selectedRowKeys"
            @check="checkDepartments"
            v-model:selected-keys="selectedKeys"
            v-model:expanded-keys="expandedKeys"
            :load-data="loadChildren"
            :loaded-keys="loadedKeys"
            :tree-data="treeData"
            :field-names="{ key: 'id', title: 'name', children: 'children' }"
            block-node
          >
            <template #title="node">
              <a-button
                v-if="node.more"
                size="small"
                type="link"
                :loading="tree.pending.value.has(node.more)"
                @click.stop="tree.loadPage(node.more, true)"
              >
                {{ $t('common.more') }}
              </a-button>
              <div v-else class="organization-node">
                <SiblingOrder :order="siblingOrder" :id="node.id" />
                <span class="min-w-0 truncate" :title="pathText(node) || node.name">
                  {{ node.name }}
                  <small v-if="pathText(node)" class="organization-node-path">{{
                    pathText(node)
                  }}</small>
                </span>
                <a-tag v-if="!manual(node)" class="ms-2" color="blue">
                  {{ $t('identity.synced') }}
                </a-tag>
                <span
                  v-else-if="node.id !== ALL_ORGANIZATIONS && node.id !== UNASSIGNED_DEPARTMENT"
                  class="organization-node-actions"
                >
                  <a-button
                    v-access:code="'system:dept:add'"
                    type="text"
                    size="small"
                    :aria-label="$t('identity.addChild')"
                    @click.stop="addChild(node)"
                  >
                    +
                  </a-button>
                </span>
              </div>
            </template>
          </a-tree>
        </a-spin>
      </aside>
      <section class="organization-members">
        <div class="organization-heading">
          <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
            <h3>
              {{
                selected?.name ||
                $t(
                  selectedKeys[0] === UNASSIGNED_DEPARTMENT
                    ? 'identity.employees.unassigned'
                    : 'identity.organization.all',
                )
              }}
            </h3>
            <p v-if="selected?.leaderUserName">
              {{ labelValue($t('system.texts.personInCharge'), selected.leaderUserName) }}
            </p>
            <span v-if="selected" class="inline-flex items-center gap-2">
              {{ $t('system.texts.status') }}
              <TableStatusSwitch
                v-if="manual(selected)"
                v-access:code="'system:dept:edit'"
                :checked="selected.status === 1"
                :request="(checked: boolean) => handleStatusChange(selected!, checked)"
              />
              <DictTag v-else type="sys_common_status" :value="selected.status" />
            </span>
            <a-tag v-if="selected && !manual(selected)" color="blue">
              {{ $t('identity.sourceOwned') }}
            </a-tag>
          </div>
          <a-space v-if="selected && manual(selected)">
            <a-button v-access:code="'system:dept:edit'" @click="handleEdit(selected)">
              {{ $t('system.texts.edit') }}
            </a-button>
            <a-button v-access:code="'system:dept:delete'" danger @click="handleDelete(selected)">
              {{ $t('system.texts.delete') }}
            </a-button>
          </a-space>
        </div>
        <a-descriptions v-if="selected" class="mb-2" size="small" :column="2">
          <a-descriptions-item :label="$t('identity.createdBy')">
            {{ formatAuditActor(selected.createdBy, selected.createdByName) }} ·
            {{ formatDateTime(selected.createdAt) }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('identity.updatedBy')">
            {{ formatAuditActor(selected.updatedBy, selected.updatedByName) }} ·
            {{ formatDateTime(selected.updatedAt) }}
          </a-descriptions-item>
        </a-descriptions>
        <DepartmentEmployees
          split
          :dept-id="selected?.id"
          :unassigned="selectedKeys[0] === UNASSIGNED_DEPARTMENT"
        />
      </section>
      <DeptEdit
        v-model:open="editOpen"
        :record="editRecord"
        :initial-pid="initialPid"
        @success="handleSuccess"
      />
    </div>
  </BusinessDataView>
</template>

<style scoped>
.organization-layout {
  display: grid;
  grid-template-columns: clamp(220px, 20vw, 300px) minmax(0, 1fr);
  gap: 24px;
}

.organization-tree {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  padding-inline-end: 20px;
  border-inline-end: 1px solid var(--ant-color-border-secondary);
}

.organization-tree :deep(.organization-tree__body) {
  overflow: auto;
  overscroll-behavior: contain;
}

.organization-members {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}

.organization-heading {
  display: flex;
  gap: 16px;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
}

.organization-heading h3 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  overflow-wrap: anywhere;
}

.organization-heading p {
  margin: 0;
  color: var(--ant-color-text-secondary);
  overflow-wrap: anywhere;
}

/* 树节点标题默认按内容撑开，长部门名会把树撑出横向滚动；让标题能收窄，节点里的名称才能省略。 */
.organization-tree :deep(.ant-tree-node-content-wrapper),
.organization-tree :deep(.ant-tree-title) {
  min-width: 0;
}

.organization-tree :deep(.ant-tree-title) {
  display: block;
}

.organization-node {
  display: flex;
  align-items: center;
  min-width: 0;
  min-height: 32px;
}

.organization-node-actions {
  margin-inline-start: auto;
}

.organization-node-path {
  margin-inline-start: 6px;
  color: var(--ant-color-text-secondary);
}

@media (width > 900px) {
  .organization-layout {
    flex: 1 0 var(--list-min-height);
    grid-template-rows: minmax(0, 1fr);
    height: 0;
  }

  .organization-members {
    /* 分栏高度还包含部门信息、成员筛选和分页，工具栏换行时保留可用的表体。 */
    --list-min-height: 144px;

    overflow: auto;
    overscroll-behavior: contain;
  }

  .organization-members :deep(.app-table--main .ant-table-pagination) {
    margin-block: 8px 4px;
  }
}

@media (width <= 900px) {
  .organization-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .organization-tree {
    max-height: 280px;
    padding-bottom: 16px;
    border-inline-end: 0;
    border-bottom: 1px solid var(--ant-color-border-secondary);
  }
}
</style>
