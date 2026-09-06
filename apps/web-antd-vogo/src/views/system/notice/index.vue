<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteNoticeApi,
  getNoticeListApi,
  type NoticeApi,
  setNoticeStatusApi,
} from '#/api/system/notice';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

import NoticeEdit from './edit.vue';

defineOptions({ name: 'NoticeManagement' });

const loading = ref(false);
const dataSource = ref<NoticeApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<NoticeApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  title: '',
  type: undefined as number | undefined,
  status: undefined as number | undefined,
});

const typeMap = computed<Record<number, { color: string; label: string }>>(() => ({
  1: { color: 'blue', label: $t('system.texts.notice') },
  2: { color: 'green', label: $t('system.texts.announcement') },
}));

const columns = computed(() => [
  { dataIndex: 'title', title: $t('system.texts.title'), width: 280 },
  { dataIndex: 'type', title: $t('system.texts.type'), width: 100 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 100 },
  { dataIndex: 'sort', title: $t('system.texts.sortOrder'), width: 80 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 160 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<NoticeApi.Item>({
  deleteRequest: deleteNoticeApi,
  onSuccess: loadData,
});

async function loadData() {
  loading.value = true;
  try {
    const data = await getNoticeListApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
      title: searchForm.title || undefined,
      type: searchForm.type,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.title = '';
  searchForm.type = undefined;
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: NoticeApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: NoticeApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteArg0', { arg0: record.title }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteNoticeApi([record.id]);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function handleStatusChange(record: NoticeApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setNoticeStatusApi(record.id, status);
    record.status = status;
    message.success($t('system.texts.operationSuccessful'));
  } catch {
    // Restore the previous status.
  }
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadData();
});

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}
</script>

<template>
  <BusinessDataView resource="system:notice" @restored="loadData" @change="handleDataViewChange">
    <div class="p-4">
      <a-card class="mb-4">
        <a-form layout="inline">
          <a-form-item :label="$t('system.texts.title')">
            <a-input
              v-model:value="searchForm.title"
              allow-clear
              :placeholder="$t('system.texts.enterATitle')"
            />
          </a-form-item>
          <a-form-item :label="$t('system.texts.type')">
            <a-select
              v-model:value="searchForm.type"
              :style="{ width: '120px' }"
              allow-clear
              :placeholder="$t('system.texts.select')"
            >
              <a-select-option :value="1">{{ $t('system.texts.notice') }}</a-select-option>
              <a-select-option :value="2">{{ $t('system.texts.announcement') }}</a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item :label="$t('system.texts.status')">
            <a-select
              v-model:value="searchForm.status"
              :style="{ width: '120px' }"
              allow-clear
              :placeholder="$t('system.texts.select')"
            >
              <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
              <a-select-option :value="2">{{ $t('system.texts.disabled') }}</a-select-option>
            </a-select>
          </a-form-item>
          <a-form-item>
            <a-button type="primary" @click="handleSearch">
{{
              $t('system.texts.search2')
            }}
</a-button>
            <a-button class="ml-2" @click="handleReset">{{ $t('system.texts.reset') }}</a-button>
          </a-form-item>
        </a-form>
      </a-card>

      <a-card>
        <div class="mb-4 flex items-center justify-between">
          <span class="text-lg font-medium">{{ $t('system.texts.noticesAndAnnouncements') }}</span>
          <a-button type="primary" @click="handleAdd">
            {{ $t('system.texts.addAnnouncement') }}
          </a-button>
        </div>
        <TableBatchActions
          allow-delete
          delete-access-code="system:notice:delete"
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
            showSizeChanger: true,
            showTotal: (total: number) => $t('system.texts.arg0Items', { arg0: total }),
          }"
          :row-selection="batchRowSelection"
          row-key="id"
          size="middle"
          @change="handleTableChange"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'type'">
              <a-tag :color="typeMap[record.type]?.color ?? 'default'">
                {{ typeMap[record.type]?.label ?? $t('system.texts.unknown') }}
              </a-tag>
            </template>
            <template v-if="column.dataIndex === 'status'">
              <TableStatusSwitch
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

      <NoticeEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    </div>
  </BusinessDataView>
</template>
