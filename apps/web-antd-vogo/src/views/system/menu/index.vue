<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { deleteMenuApi, getMenuListApi, type MenuApi, setMenuStatusApi } from '#/api/system/menu';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { localizeBuiltInMenuTitle } from '#/utils/navigation';

import MenuEdit from './edit.vue';

defineOptions({ name: 'MenuManagement' });

const loading = ref(false);
const dataSource = ref<MenuApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<MenuApi.Item | undefined>();

/** Menu type labels. */
const menuTypeMap = computed<Record<number, string>>(() => ({
  0: $t('system.texts.directory'),
  1: $t('system.texts.menu'),
  2: $t('system.texts.button'),
}));

const columns = computed(() => [
  { dataIndex: 'title', title: $t('system.texts.menuTitle'), width: 200 },
  { dataIndex: 'name', title: $t('system.texts.menuName'), width: 160 },
  { dataIndex: 'icon', title: $t('system.texts.icon'), width: 160 },
  { dataIndex: 'type', title: $t('system.texts.type'), width: 80 },
  { dataIndex: 'path', title: $t('system.texts.routePath'), width: 180 },
  { dataIndex: 'component', title: $t('system.texts.componentPath'), width: 200 },
  { dataIndex: 'authCode', title: $t('system.texts.permissionIdentifier'), width: 160 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 80 },
  { dataIndex: 'sort', title: $t('system.texts.sortOrder'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 160 },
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

async function loadData() {
  loading.value = true;
  try {
    dataSource.value = await getMenuListApi();
  } finally {
    loading.value = false;
  }
}

async function handleStatusChange(record: MenuApi.Item, checked: boolean) {
  await setMenuStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('system.texts.operationSuccessful'));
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
      arg0: localizeBuiltInMenuTitle(record),
    }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteMenuApi([record.id]);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <BusinessDataView
    resource="system:menu"
    :fields="[
      { key: 'title', title: $t('system.texts.menuName') },
      { key: 'path', title: $t('system.texts.routePath') },
      { key: 'auth_code', title: $t('system.texts.permissionIdentifier') },
    ]"
    @change="clearBatchSelection"
    @restored="loadData"
  >
    <div class="p-4">
      <a-card>
        <div class="mb-4 flex items-center justify-between">
          <span class="text-lg font-medium">{{ $t('system.texts.menuManagement') }}</span>
          <a-button type="primary" @click="handleAdd">{{ $t('system.texts.addMenu') }}</a-button>
        </div>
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
        <a-table
          :columns="columns"
          :data-source="dataSource"
          :loading="loading"
          :pagination="false"
          :row-selection="batchRowSelection"
          :scroll="{ x: 'max-content' }"
          children-column-name="children"
          default-expand-all-rows
          row-key="id"
          size="middle"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'title'">
              {{ localizeBuiltInMenuTitle(record) }}
            </template>
            <template v-else-if="column.dataIndex === 'type'">
              <a-tag :color="record.type === 0 ? 'blue' : record.type === 1 ? 'green' : 'orange'">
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
            <template v-else-if="column.key === 'action'">
              <a-button size="small" type="link" @click="handleEdit(record)">
                {{ $t('system.texts.edit') }}
              </a-button>
              <a-button danger size="small" type="link" @click="handleDelete(record)">
                {{ $t('system.texts.delete') }}
              </a-button>
            </template>
          </template>
        </a-table>
      </a-card>

      <MenuEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    </div>
  </BusinessDataView>
</template>
