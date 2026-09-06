<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { deletePostApi, getPostListApi, type PostApi, setPostStatusApi } from '#/api/system/post';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';

import PostEdit from './edit.vue';

defineOptions({ name: 'PostManagement' });

const loading = ref(false);
const dataSource = ref<PostApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<PostApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: '',
  status: undefined as number | undefined,
});

const columns = computed(() => [
  { dataIndex: 'name', title: $t('system.texts.postName'), width: 220 },
  { dataIndex: 'code', title: $t('system.texts.postCode'), width: 180 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 100 },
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
} = useTableBatchSelection<PostApi.Item>({
  deleteRequest: deletePostApi,
  onSuccess: loadData,
  statusRequest: (ids, enabled) => setPostStatusApi(ids, enabled ? 1 : 2),
});

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getPostListApi({
      name: searchForm.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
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
  searchForm.name = '';
  searchForm.status = undefined;
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: PostApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: PostApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deletePostArg0', { arg0: record.name }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deletePostApi([record.id]);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function handleStatusChange(record: PostApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setPostStatusApi([record.id], status);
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
</script>

<template>
  <BusinessDataView
    resource="system:post"
    :fields="[
      { key: 'name', title: $t('system.texts.postName') },
      { key: 'code', title: $t('system.texts.postCode') },
    ]"
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <div class="p-4">
      <a-card class="mb-4">
        <a-form layout="inline">
          <a-form-item :label="$t('system.texts.postName')">
            <a-input
              v-model:value="searchForm.name"
              allow-clear
              :placeholder="$t('system.texts.enterAPostName')"
            />
          </a-form-item>
          <a-form-item :label="$t('system.texts.status')">
            <a-select
              v-model:value="searchForm.status"
              :style="{ width: '120px' }"
              allow-clear
              :placeholder="$t('system.texts.select')"
            >
              <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
              <a-select-option :value="0">{{ $t('system.texts.disabled') }}</a-select-option>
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
          <span class="text-lg font-medium">{{ $t('system.texts.postManagement') }}</span>
          <a-button type="primary" @click="handleAdd">{{ $t('system.texts.addPost') }}</a-button>
        </div>
        <TableBatchActions
          allow-delete
          allow-status
          delete-access-code="system:post:delete"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="system:post:edit"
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

      <PostEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
    </div>
  </BusinessDataView>
</template>
