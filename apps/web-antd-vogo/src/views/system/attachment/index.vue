<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  type AttachmentApi,
  deleteAttachmentApi,
  getAttachmentListApi,
  getAttachmentUsageApi,
  signAttachmentUrlApi,
  uploadAttachmentApi,
} from '#/api/system/attachment';
import BusinessDataView from '#/components/business-data-view.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';

defineOptions({ name: 'AttachmentManagement' });

const loading = ref(false);
const uploading = ref(false);
const dataSource = ref<AttachmentApi.Item[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  name: '',
  ext: '',
  driver: '',
});

const columns = computed(() => [
  { dataIndex: 'name', title: $t('system.texts.fileName'), width: 280 },
  { dataIndex: 'ext', title: $t('system.texts.fileType'), width: 100 },
  { dataIndex: 'size', title: $t('system.texts.fileSize'), width: 120 },
  { dataIndex: 'driver', title: $t('system.texts.storageMethod'), width: 100 },
  { dataIndex: 'mimeType', title: $t('system.texts.mimeType'), width: 180 },
  { dataIndex: 'createdAt', title: $t('system.texts.uploadedAt'), width: 180 },
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 150 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<AttachmentApi.Item>({
  deleteRequest: deleteAttachmentApi,
  onSuccess: loadData,
});

/** Format the file size. */
function formatSize(size: number): string {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(2)} KB`;
  if (size < 1024 * 1024 * 1024) return `${(size / 1024 / 1024).toFixed(2)} MB`;
  return `${(size / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

const MB = 1024 * 1024;
const usage = ref<AttachmentApi.Usage>({ fileCount: 0, quotaMb: 0, totalSize: 0 });
const usagePercent = computed(() =>
  usage.value.quotaMb > 0
    ? Math.min(100, Math.round((usage.value.totalSize / (usage.value.quotaMb * MB)) * 100))
    : 0,
);

const usageText = computed(() =>
  usage.value.quotaMb > 0
    ? `${formatSize(usage.value.totalSize)} / ${formatSize(usage.value.quotaMb * MB)}`
    : formatSize(usage.value.totalSize),
);

async function loadUsage() {
  usage.value = await getAttachmentUsageApi();
}

async function loadData() {
  loading.value = true;
  try {
    void loadUsage();
    const data = await getAttachmentListApi({
      driver: searchForm.driver || undefined,
      ext: searchForm.ext || undefined,
      name: searchForm.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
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
  searchForm.ext = '';
  searchForm.driver = '';
  pagination.current = 1;
  loadData();
}

function handleDelete(record: AttachmentApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteFileArg0', { arg0: record.name }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteAttachmentApi([record.id]);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function handleOpen(record: AttachmentApi.Item) {
  const data = await signAttachmentUrlApi(record.id);
  globalThis.open(data.url, '_blank', 'noopener,noreferrer');
}

async function handleUpload(options: any) {
  const { file, onError, onSuccess } = options;
  uploading.value = true;
  try {
    await uploadAttachmentApi(file as File);
    message.success($t('system.texts.uploadSuccessful'));
    onSuccess?.({});
    await loadData();
  } catch (error) {
    onError?.(error);
  } finally {
    uploading.value = false;
  }
}

onMounted(() => {
  loadData();
});

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

useFieldAccess('system:attachment');
</script>

<template>
  <BusinessDataView
    :title="$t('system.texts.fileManagement')"
    resource="system:attachment"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form layout="inline">
        <a-form-item :label="$t('system.texts.fileName')" data-field="name" data-field-query>
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :placeholder="$t('system.texts.enterAFileName')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.fileType')" data-field="ext" data-field-query>
          <a-input
            v-model:value="searchForm.ext"
            allow-clear
            :placeholder="$t('system.texts.enterAFileType')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.storageMethod')" data-field="driver" data-field-query>
          <a-input
            v-model:value="searchForm.driver"
            allow-clear
            :placeholder="$t('system.texts.enterAStorageMethod')"
          />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">
            {{ $t('system.texts.search2') }}
          </a-button>
          <a-button class="ml-2" @click="handleReset">{{ $t('system.texts.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <TableBatchActions
        allow-delete
        delete-access-code="system:attachment:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
      />
      <a-upload :custom-request="handleUpload" :show-upload-list="false">
        <a-button v-access:code="'system:attachment:upload'" :loading="uploading" type="primary">
          {{ $t('system.texts.uploadFile') }}
        </a-button>
      </a-upload>
    </template>
    <div class="px-5 pb-5">
      <div class="mb-3 flex flex-wrap items-center gap-x-6 gap-y-2 text-sm" data-attachment-usage>
        <span>{{ $t('system.texts.storageUsed') }}：{{ usageText }}</span>
        <a-progress
          v-if="usage.quotaMb > 0"
          class="!m-0 w-48"
          :percent="usagePercent"
          size="small"
          :status="usagePercent >= 90 ? 'exception' : 'normal'"
        />
        <span v-else class="text-muted-foreground">
          {{ $t('system.texts.storageQuota') }}：{{ $t('system.texts.storageUnlimited') }}
        </span>
        <span>{{ $t('system.texts.fileCount') }}：{{ usage.fileCount }}</span>
      </div>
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
          <template v-if="column.dataIndex === 'size'">
            {{ formatSize(record.size) }}
          </template>
          <template v-if="column.key === 'action'">
            <a-button
              v-access:code="'system:attachment:list'"
              size="small"
              type="link"
              @click="handleOpen(record)"
            >
              {{ $t('system.texts.open') }}
            </a-button>
            <a-button
              v-access:code="'system:attachment:delete'"
              danger
              size="small"
              type="link"
              @click="handleDelete(record)"
            >
              {{ $t('system.texts.delete') }}
            </a-button>
          </template>
        </template>
      </a-table>
    </div>
  </BusinessDataView>
</template>
