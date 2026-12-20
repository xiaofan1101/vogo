<script lang="ts" setup>
import type { DeptApi } from '#/api/system/dept';
import type { ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import { deleteDeptApi, getDeptListApi, setDeptStatusApi, sortDeptApi } from '#/api/system/dept';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import DictTag from '#/components/dict-tag.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import SiblingOrder from '#/components/sibling-order.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { hasOrderFilters, useSiblingOrder } from '#/composables/use-sibling-order';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { formatAuditActor } from '#/utils/audit-columns';
import {
  completeListFilterFields,
  matchesCompleteListFilters,
} from '#/utils/complete-list-filter-fields';
import { filterListTree, resetListFilters } from '#/utils/list-filters';
import { labelValue } from '#/utils/list-text';

import DeptEdit from './edit.vue';
import DepartmentEmployees from './employees.vue';

defineOptions({ name: 'DeptManagement' });
const { hasAccessByCodes } = useAccess();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() => completeListFilterFields('dept'));
const loading = ref(false);
const dataSource = ref<DeptApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<DeptApi.Item | undefined>();

const ALL_ORGANIZATIONS = 'all-organizations';
const UNASSIGNED_DEPARTMENT = 'unassigned-department';
const selectedKeys = ref<string[]>([ALL_ORGANIZATIONS]);
const canEdit = computed(() => hasAccessByCodes(['system:dept:edit']));
const canBatch = computed(() => canEdit.value || hasAccessByCodes(['system:dept:delete']));
// 按完整部门树判断，避免搜索隐藏子节点后把父部门误判为空部门。
const manualLeaves = computed(
  () =>
    new Set(
      flatten(dataSource.value)
        .filter((node) => manual(node) && !node.children?.length)
        .map((node) => node.id),
    ),
);
const canDeleteSelection = computed(() =>
  selectedRowKeys.value.every((id) => manualLeaves.value.has(String(id))),
);
const { clearSelection, handleBatchDelete, handleBatchStatus, selectedRowKeys, loadingAction } =
  useTableBatchSelection<DeptApi.Item>({
    deleteRequest: deleteDeptApi,
    statusRequest: (ids, enabled) => setDeptStatusApi(ids, enabled ? 1 : 2),
    onSuccess: loadData,
  });
function checkableNodes(nodes: DeptApi.Item[]): DeptApi.Item[] {
  return nodes.map((node) => ({
    ...node,
    disableCheckbox: !manual(node) || (!canEdit.value && !manualLeaves.value.has(node.id)),
    children: node.children ? checkableNodes(node.children) : undefined,
  }));
}
function checkDepartments(value: string[] | { checked: string[] }) {
  if (loadingAction.value || loading.value) return;
  selectedRowKeys.value = Array.isArray(value) ? value : value.checked;
}
const treeData = computed(() => [
  {
    id: ALL_ORGANIZATIONS,
    disableCheckbox: true,
    name: $t('identity.organization.all'),
    children: [
      ...checkableNodes(filteredList.value),
      {
        id: UNASSIGNED_DEPARTMENT,
        disableCheckbox: true,
        name: $t('identity.employees.unassigned'),
      },
    ],
  },
]);
const expandedKeys = ref<string[]>([]);
const initialPid = ref('0');
function flatten(nodes: DeptApi.Item[]): DeptApi.Item[] {
  return nodes.flatMap((n) => [n, ...flatten(n.children || [])]);
}
const selected = computed(() =>
  flatten(dataSource.value).find((n) => n.id === selectedKeys.value[0]),
);
const manual = (node: DeptApi.Item) => !node.identitySourceId || node.identitySourceId === '0';
function addChild(node: DeptApi.Item) {
  initialPid.value = node.id;
  editRecord.value = undefined;
  editOpen.value = true;
}
async function loadData() {
  loading.value = true;
  try {
    dataSource.value = await getDeptListApi();
    if (expandedKeys.value.length === 0)
      expandedKeys.value = [ALL_ORGANIZATIONS, ...dataSource.value.map((n) => n.id)];
    if (
      selectedKeys.value.length > 0 &&
      selectedKeys.value[0] !== ALL_ORGANIZATIONS &&
      selectedKeys.value[0] !== UNASSIGNED_DEPARTMENT &&
      !flatten(dataSource.value).some((n) => n.id === selectedKeys.value[0])
    )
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
const listSearch = reactive({ keyword: '', status: undefined as number | undefined });
// 树和菜单对已加载的数据做本地筛选，只有刷新才重新请求列表。
const {
  applied,
  apply: handleListSearch,
  refresh,
} = useListQuery({
  filters: () => ({ listSearch, extraFilters }),
  load: loadData,
  clearSelection,
});
const filteredList = computed(() =>
  filterListTree(dataSource.value, (item) => {
    const keyword = applied.value.listSearch.keyword.trim().toLocaleLowerCase();
    return (
      matchesCompleteListFilters(item, applied.value.extraFilters) &&
      (!keyword ||
        [item.name, item.leaderUserName].some((value) =>
          value?.toLocaleLowerCase().includes(keyword),
        )) &&
      (applied.value.listSearch.status === undefined ||
        item.status === applied.value.listSearch.status)
    );
  }),
);
function handleListReset() {
  resetListFilters(extraFilters);
  Object.assign(listSearch, { keyword: '', status: undefined });
  handleListSearch();
}

const orderFields = useFieldAccess('system:dept');
const siblingOrder = useSiblingOrder(
  () => dataSource.value,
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
            :tree-data="treeData"
            :field-names="{ key: 'id', title: 'name', children: 'children' }"
            block-node
          >
            <template #title="node">
              <div class="organization-node">
                <SiblingOrder :order="siblingOrder" :id="node.id" />
                <span class="truncate" :title="node.name">{{ node.name }}</span>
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
