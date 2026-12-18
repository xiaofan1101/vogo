<script lang="ts" setup>
import type { MenuApi } from '#/api/system/menu';
import type { ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import { deleteMenuApi, getMenuListApi, setMenuStatusApi, sortMenuApi } from '#/api/system/menu';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import {
  completeListFilterFields,
  matchesCompleteListFilters,
} from '#/utils/complete-list-filter-fields';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { filterListTree, resetListFilters } from '#/utils/list-filters';
import { StepUpInterrupted } from '#/utils/response-error-code';

import MenuEdit from './edit.vue';
import { moveMenu } from './menu-sort';
import { MENU_TYPE, MENU_TYPES } from './menu-type';

defineOptions({ name: 'MenuManagement' });

const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() => completeListFilterFields('menu'));
const loading = ref(false);
const dataSource = ref<MenuApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<MenuApi.Item | undefined>();

/** Menu type labels. */
const menuTypeMap = computed<Record<number, string>>(() => ({
  [MENU_TYPE.directory]: $t('system.texts.directory'),
  [MENU_TYPE.menu]: $t('system.texts.menu'),
  [MENU_TYPE.button]: $t('system.texts.button'),
}));

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'title',
    ellipsis: true,
    title: $t('system.texts.menuTitle'),
    width: 200,
  },
  { dataIndex: 'name', ellipsis: true, title: $t('system.texts.menuName'), width: 160 },
  { dataIndex: 'icon', ellipsis: true, title: $t('system.texts.icon'), width: 160 },
  { dataIndex: 'type', title: $t('system.texts.type'), width: 80 },
  { dataIndex: 'path', ellipsis: true, title: $t('system.texts.routePath'), width: 220 },
  { dataIndex: 'component', ellipsis: true, title: $t('system.texts.componentPath'), width: 240 },
  {
    dataIndex: 'authCode',
    ellipsis: true,
    title: $t('system.texts.permissionIdentifier'),
    width: 220,
  },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
  {
    dataIndex: 'sort',
    align: 'right' as const,
    title: $t('system.texts.sortOrder'),
    width: LIST_WIDTH.sort,
  },
  ...createAuditColumns(),
  createActionColumn(2),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<MenuApi.Item>({
  deleteRequest: deleteMenuApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setMenuStatusApi(ids, enabled ? 1 : 2),
});

// 菜单在挂载后才加载，表格的 default-expand-all-rows 只在创建时生效，所以由页面控制展开：
// 首次加载和每次筛选后展开全部，之后的重新加载保留用户的展开状态。
const expandedRowKeys = ref<string[]>([]);
function menuIds(items: MenuApi.Item[]): string[] {
  return items.flatMap((item) => [item.id, ...menuIds(item.children ?? [])]);
}

async function loadData() {
  loading.value = true;
  try {
    dataSource.value = await getMenuListApi();
    if (expandedRowKeys.value.length === 0) expandedRowKeys.value = menuIds(dataSource.value);
  } finally {
    loading.value = false;
  }
}

async function handleStatusChange(record: MenuApi.Item, checked: boolean) {
  try {
    await setMenuStatusApi([record.id], checked ? 1 : 2);
    record.status = checked ? 1 : 2;
    message.success($t('system.texts.operationSuccessful'));
    await loadData();
  } catch (error) {
    if (!(error instanceof StepUpInterrupted)) throw error;
  }
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: MenuApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: MenuApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteMenuArg0', {
      arg0: record.title,
    }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      try {
        await deleteMenuApi([record.id]);
        // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
        clearBatchSelection();
        message.success($t('system.texts.operationSuccessful'));
        await loadData();
      } catch (error) {
        if (!(error instanceof StepUpInterrupted)) throw error;
      }
    },
  });
}

function handleSuccess() {
  loadData();
}

const { hasAccessByCodes } = useAccess();
const menuFields = useFieldAccess('system:menu');
// Drag sorting rewrites the sort field, so it follows the field permission as well.
const canSort = computed(
  () => hasAccessByCodes(['system:menu:edit']) && menuFields.canEdit('sort'),
);
const draggingId = ref<string>();

async function handleDrop(target: MenuApi.Item) {
  const draggedId = draggingId.value;
  draggingId.value = undefined;
  const order = draggedId ? moveMenu(dataSource.value, draggedId, target.id) : undefined;
  if (!order) return;
  await sortMenuApi(order.pid, order.ids);
  message.success($t('system.texts.operationSuccessful'));
  await loadData();
}

// 拖动整行调整同级顺序；跨父级移动请在编辑里修改上级菜单。
function menuRowProps(record: MenuApi.Item) {
  if (!canSort.value) return {};
  return {
    draggable: true,
    onDragend: () => {
      draggingId.value = undefined;
    },
    onDragover: (event: DragEvent) => {
      if (draggingId.value && moveMenu(dataSource.value, draggingId.value, record.id))
        event.preventDefault();
    },
    onDragstart: (event: DragEvent) => {
      event.stopPropagation();
      draggingId.value = record.id;
      if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
    },
    onDrop: (event: DragEvent) => {
      event.preventDefault();
      void handleDrop(record);
    },
  };
}

onMounted(() => {
  loadData();
});
const listSearch = reactive({
  keyword: '',
  status: undefined as number | undefined,
  type: undefined as number | undefined,
});
// 树和菜单对已加载的数据做本地筛选，只有刷新才重新请求列表。
const { applied, apply, refresh } = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => ({ listSearch, extraFilters }),
  load: loadData,
});
const filteredList = computed(() =>
  filterListTree(dataSource.value, (item) => {
    const keyword = applied.value.listSearch.keyword.trim().toLocaleLowerCase();
    return (
      matchesCompleteListFilters(item, applied.value.extraFilters) &&
      (!keyword ||
        [item.title, item.name, item.path, item.authCode, item.component].some((value) =>
          value?.toLocaleLowerCase().includes(keyword),
        )) &&
      (applied.value.listSearch.status === undefined ||
        item.status === applied.value.listSearch.status) &&
      (applied.value.listSearch.type === undefined || item.type === applied.value.listSearch.type)
    );
  }),
);
function handleListSearch() {
  apply();
  expandedRowKeys.value = menuIds(dataSource.value);
}
function handleListReset() {
  resetListFilters(extraFilters);
  Object.assign(listSearch, { keyword: '', status: undefined, type: undefined });
  handleListSearch();
}
</script>

<template>
  <BusinessDataView
    fill
    :title="$t('system.texts.menuManagement')"
    resource="system:menu"
    :fields="[
      { key: 'title', title: $t('system.texts.menuName') },
      { key: 'path', title: $t('system.texts.routePath') },
      { key: 'auth_code', title: $t('system.texts.permissionIdentifier') },
    ]"
    @change="clearBatchSelection"
    @restored="loadData"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleListSearch">
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input
            v-model:value="listSearch.keyword"
            :placeholder="$t('listFilter.menuKeyword')"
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
        <a-form-item :label="$t('listFilter.type')">
          <a-select
            v-model:value="listSearch.type"
            allow-clear
            style="width: 120px"
            :options="MENU_TYPES.map((value) => ({ label: menuTypeMap[value], value }))"
          /> </a-form-item
        ><a-form-item>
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
      <ListCreateButton v-access:code="'system:menu:add'" @click="handleAdd">
        {{ $t('system.texts.addMenu') }}
      </ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        allow-status
        delete-access-code="system:menu:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        status-access-code="system:menu:edit"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
        @disable="handleBatchStatus(false)"
        @enable="handleBatchStatus(true)"
      />
    </template>
    <a-alert
      v-if="canSort"
      class="mb-4"
      :message="$t('system.texts.dragMenuToSort')"
      show-icon
      type="info"
    />
    <a-table
      v-model:expanded-row-keys="expandedRowKeys"
      :columns="columns"
      :custom-row="menuRowProps"
      :data-source="filteredList"
      :loading="loading"
      :pagination="false"
      :row-selection="batchRowSelection"
      :scroll="{ x: 'max-content' }"
      children-column-name="children"
      row-key="id"
      size="middle"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'title'">
          <span :title="record.title">{{ record.title }}</span>
        </template>
        <template v-else-if="column.dataIndex === 'type'">
          <a-tag
            :color="
              record.type === MENU_TYPE.directory
                ? 'blue'
                : record.type === MENU_TYPE.menu
                  ? 'green'
                  : 'orange'
            "
          >
            {{ menuTypeMap[record.type as number] }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            v-access:code="'system:menu:edit'"
            :checked="record.status === 1"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'handleEdit',
              label: $t('system.texts.edit'),
              access: 'system:menu:edit',
              run: () => handleEdit(record),
            },
            {
              key: 'handleDelete',
              label: $t('system.texts.delete'),
              access: 'system:menu:delete',
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>

    <MenuEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </BusinessDataView>
</template>
