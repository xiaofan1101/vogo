<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { deleteDeptApi, type DeptApi, getDeptListApi, setDeptStatusApi } from '#/api/system/dept';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

import DeptEdit from './edit.vue';

defineOptions({ name: 'DeptManagement' });

const loading = ref(false);
const dataSource = ref<DeptApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<DeptApi.Item | undefined>();

const columns = computed(() => [
  { dataIndex: 'name', title: $t('system.texts.departmentName'), width: 220 },
  { dataIndex: 'leader', title: $t('system.texts.personInCharge'), width: 120 },
  { dataIndex: 'phone', title: $t('system.texts.contactNumber'), width: 140 },
  { dataIndex: 'email', title: $t('system.texts.email'), width: 180 },
  {
    dataIndex: 'status',
    title: $t('system.texts.status'),
    width: 80,
  },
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
} = useTableBatchSelection<DeptApi.Item>({
  deleteRequest: deleteDeptApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setDeptStatusApi(ids, enabled ? 1 : 2),
});

async function loadData() {
  loading.value = true;
  try {
    dataSource.value = await getDeptListApi();
  } finally {
    loading.value = false;
  }
}

async function handleStatusChange(record: DeptApi.Item, checked: boolean) {
  await setDeptStatusApi([record.id], checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success($t('system.texts.operationSuccessful'));
}

function handleAdd() {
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
    resource="system:dept"
    :fields="[{ key: 'name', title: $t('system.texts.departmentName') }]"
    @change="clearBatchSelection"
    @restored="loadData"
  >
    <div class="p-4">
      <a-card>
        <div class="mb-4 flex items-center justify-between">
          <span class="text-lg font-medium">{{ $t('system.texts.departmentManagement') }}</span>
          <a-button type="primary" @click="handleAdd">
            {{ $t('system.texts.addDepartment') }}
          </a-button>
        </div>
        <TableBatchActions
          allow-delete
          allow-status
          delete-access-code="system:dept:delete"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="system:dept:edit"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
          @disable="handleBatchStatus(false)"
          @enable="handleBatchStatus(true)"
        />
        <a-table
          :scroll="{ x: 'max-content' }"
          :columns="columns"
          :data-source="dataSource"
          :loading="loading"
          :pagination="false"
          :row-selection="batchRowSelection"
          children-column-name="children"
          default-expand-all-rows
          row-key="id"
          size="middle"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'status'">
              <TableStatusSwitch
                v-access:code="'system:dept:edit'"
                :checked="record.status === 1"
                :request="(checked: boolean) => handleStatusChange(record, checked)"
              />
            </template>
            <template v-if="column.key === 'action'">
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

      <DeptEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    </div>
  </BusinessDataView>
</template>
