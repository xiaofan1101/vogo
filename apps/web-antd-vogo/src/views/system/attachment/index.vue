<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';
import type { UploadRequestOption } from 'ant-design-vue/es/vc-upload/interface';

import type { AttachmentApi } from '#/api/system/attachment';

import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';

import { downloadFileFromBlob } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  beginChunkUploadApi,
  cancelChunkUploadApi,
  deleteAttachmentApi,
  downloadAttachmentsApi,
  getAttachmentListApi,
  getAttachmentReferencesApi,
  getAttachmentUsageApi,
  getChunkUploadProgressApi,
  mergeChunkUploadApi,
  renameAttachmentApi,
  signAttachmentUrlApi,
  uploadAttachmentApi,
  uploadChunkApi,
} from '#/api/system/attachment';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import ListThumbnail from '#/components/list-thumbnail.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { formatFileSize } from '#/utils/format-file-size';
import { interfaceNow } from '#/utils/interface-time';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { joinList, labelValue } from '#/utils/list-text';

import { storageDriverLabel } from '../storage-config/storage-drivers';
import { ATTACHMENT_DRIVERS, uploadedRangeParams } from './attachment-filters';
import { renamedFileName, splitFileName } from './attachment-rename';
import { needsChunkedUpload } from './chunked-upload';
import LargeUploadList from './large-upload-list.vue';
import { useLargeUploads } from './large-uploads';
import { uploadProblem } from './upload-check';
import { createUploadQueue } from './upload-queue';

defineOptions({ name: 'AttachmentManagement' });
const { listExport, setListExport } = useListExport();
const loading = ref(false);
const uploading = ref(false);
const dataSource = ref<AttachmentApi.Item[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const listTotal = useListTotal();
const searchForm = reactive({
  name: '',
  ext: '',
  driver: '',
  uploader: '',
  uploadedRange: undefined as [string, string] | undefined,
});
// 引用来源表在界面上的名称；vue-i18n 按点拆分键名，表名里的点换成下划线。
const REFERENCE_TABLES = new Set([
  'public.tenant_contract',
  'public.tenant_invoice',
  'sys_export_task',
  'sys_gallery_image',
  'tenant_member',
]);
const PREVIEW_TYPES = new Set([
  'application/pdf',
  'image/bmp',
  'image/gif',
  'image/jpeg',
  'image/png',
  'image/webp',
]);

// 存储配置名只对平台返回，租户看不到这一列。
const showStorageConfig = computed(() => dataSource.value.some((item) => item.storageConfigName));
const columns = computed(() => [
  { key: 'preview', title: $t('system.texts.preview'), width: 80 },
  { dataIndex: 'name', ellipsis: true, title: $t('system.texts.fileName'), width: 280 },
  { dataIndex: 'ext', title: $t('system.texts.fileType'), width: 100 },
  { dataIndex: 'size', align: 'right' as const, title: $t('system.texts.fileSize'), width: 120 },
  { dataIndex: 'driver', title: $t('system.texts.storageMethod'), width: 130 },
  ...(showStorageConfig.value
    ? [
        {
          dataIndex: 'storageConfigName',
          title: $t('system.texts.storageConfiguration'),
          width: LIST_WIDTH.name,
        },
      ]
    : []),
  { dataIndex: 'mimeType', ellipsis: true, title: $t('system.texts.mimeType'), width: 240 },
  { dataIndex: 'createdByName', title: $t('system.texts.uploadedBy'), width: LIST_WIDTH.actor },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('system.texts.uploadedAt'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn('more'),
]);

function canPreview(record: AttachmentApi.Item) {
  const [mimeType = ''] = record.mimeType.split(';');
  return PREVIEW_TYPES.has(mimeType.trim());
}

function referenceTableName(table: string) {
  return REFERENCE_TABLES.has(table)
    ? $t(`system.texts.attachmentReferenceTables.${table.replaceAll('.', '_')}`)
    : table;
}
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedIds: batchSelectedIds,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<AttachmentApi.Item>({
  deleteRequest: deleteAttachmentApi,
  onSuccess: loadData,
});

// 与后端单次打包上限一致。
const ARCHIVE_MAX_FILES = 50;
const archiving = ref(false);
async function handleBatchDownload() {
  if (batchSelectedIds.value.length > ARCHIVE_MAX_FILES) {
    message.warning($t('system.texts.archiveTooManyArg0', { arg0: ARCHIVE_MAX_FILES }));
    return;
  }
  archiving.value = true;
  try {
    const blob = await downloadAttachmentsApi(batchSelectedIds.value);
    downloadFileFromBlob({
      fileName: `files-${interfaceNow().format('YYYYMMDD-HHmmss')}.zip`,
      source: blob,
    });
  } finally {
    archiving.value = false;
  }
}

const renameOpen = ref(false);
const renaming = ref(false);
const renameTarget = ref<AttachmentApi.Item>();
const renameStem = ref('');
const renameExt = ref('');
function handleRename(record: AttachmentApi.Item) {
  const parts = splitFileName(record.name);
  renameTarget.value = record;
  renameStem.value = parts.stem;
  renameExt.value = parts.ext;
  renameOpen.value = true;
}
async function handleRenameSubmit() {
  const name = renamedFileName(renameStem.value, renameExt.value);
  if (!renameTarget.value || !name) {
    message.warning($t('system.texts.fileNameInvalid'));
    return;
  }
  renaming.value = true;
  try {
    await renameAttachmentApi(renameTarget.value.id, name);
    message.success($t('system.texts.operationSuccessful'));
    renameOpen.value = false;
    await loadData();
  } finally {
    renaming.value = false;
  }
}

const MB = 1024 * 1024;
const usage = ref<AttachmentApi.Usage>({
  allowedExt: [],
  fileCount: 0,
  maxSizeMb: 0,
  quotaMb: 0,
  totalSize: 0,
});
const usagePercent = computed(() =>
  usage.value.quotaMb > 0
    ? Math.min(100, Math.round((usage.value.totalSize / (usage.value.quotaMb * MB)) * 100))
    : 0,
);

const usageText = computed(() =>
  usage.value.quotaMb > 0
    ? `${formatFileSize(usage.value.totalSize)} / ${formatFileSize(usage.value.quotaMb * MB)}`
    : formatFileSize(usage.value.totalSize),
);

async function loadUsage() {
  usage.value = await getAttachmentUsageApi();
}

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    void loadUsage();
    const listParams = {
      driver: applied.value.driver || undefined,
      ext: applied.value.ext || undefined,
      name: applied.value.name || undefined,
      uploader: applied.value.uploader || undefined,
      ...uploadedRangeParams(applied.value.uploadedRange),
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getAttachmentListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('attachment', listParams, data);

    dataSource.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getAttachmentListApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

function handleTableChange(pag: TablePaginationConfig) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  loadData();
}

const {
  sorting,
  applied,
  refresh,
  search: handleSearch,
} = useListQuery({
  filters: () => searchForm,
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

function handleReset() {
  sorting.reset();
  searchForm.name = '';
  searchForm.ext = '';
  searchForm.driver = '';
  searchForm.uploader = '';
  searchForm.uploadedRange = undefined;
  handleSearch();
}

function handleDelete(record: AttachmentApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteFileArg0', { arg0: record.name }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteAttachmentApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function openFile(record: AttachmentApi.Item, disposition: AttachmentApi.Disposition) {
  const data = await signAttachmentUrlApi(record.id, disposition);
  globalThis.open(data.url, '_blank', 'noopener,noreferrer');
}

const referencesOpen = ref(false);
const referencesLoading = ref(false);
const referencesFile = ref('');
const references = ref<AttachmentApi.Reference[]>([]);

async function handleReferences(record: AttachmentApi.Item) {
  referencesFile.value = record.name;
  references.value = [];
  referencesOpen.value = true;
  referencesLoading.value = true;
  try {
    const result = await getAttachmentReferencesApi(record.id);
    references.value = result.items;
  } finally {
    referencesLoading.value = false;
  }
}

// 与服务端相同的大小和后缀限制，在上传前拦下不会通过的文件。
function beforeUpload(file: File) {
  const problem = uploadProblem(file, usage.value);
  if (!problem) return true;
  message.error(
    problem === 'tooLarge'
      ? $t('system.texts.fileTooLargeArg0Arg1', { arg0: file.name, arg1: usage.value.maxSizeMb })
      : $t('system.texts.fileTypeNotAllowedArg0', { arg0: file.name }),
  );
  return false;
}

let pendingUploads = 0;
// 一次选中很多文件时，antd 会对每个文件立即调用 customRequest；交给队列限制并发，遇到限流按 Retry-After 暂停后继续，
// 不会让超出限额的文件逐个失败。
const uploadQueue = createUploadQueue<File>({ upload: uploadAttachmentApi });

// 大于一片（8 MB）的文件分片上传，可以断点续传；列表里一次传一个，其余排队。
const largeUploads = useLargeUploads({
  api: {
    begin: beginChunkUploadApi,
    cancel: cancelChunkUploadApi,
    merge: mergeChunkUploadApi,
    progress: getChunkUploadProgressApi,
    upload: uploadChunkApi,
  },
  onDone(item) {
    message.success($t('system.texts.uploadedArg0', { arg0: item.name }));
    void loadData();
  },
});

async function cancelLargeUpload(key: string) {
  // 失败原因（例如已开始合并）由请求层提示。
  await largeUploads.cancel(key).catch(() => undefined);
}

async function handleUpload(options: UploadRequestOption) {
  const { file, onError, onSuccess } = options;
  if (needsChunkedUpload(file as File)) {
    largeUploads.add(file as File);
    onSuccess?.({});
    return;
  }
  pendingUploads++;
  uploading.value = true;
  try {
    await uploadQueue.add(file as File);
    message.success($t('system.texts.uploadedArg0', { arg0: (file as File).name }));
    onSuccess?.({});
  } catch (error) {
    onError?.(error instanceof Error ? error : new Error(String(error)));
  } finally {
    pendingUploads--;
    if (pendingUploads === 0) {
      uploading.value = false;
      await loadData();
    }
  }
}

onMounted(() => {
  loadData();
});

// 离开页面时停止大文件上传，服务器上的分片保留，回来后重新选择同一个文件即可继续。
onBeforeUnmount(() => {
  void largeUploads.stopAll();
});

function handleDataViewChange() {
  sorting.reset(true);
  listExport.value = undefined;
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

const access = useFieldAccess('system:attachment');
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('system.texts.fileManagement')"
    resource="system:attachment"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #summary>
      <div class="flex flex-wrap items-center gap-x-6 gap-y-2 text-sm" data-attachment-usage>
        <span>{{ labelValue($t('system.texts.storageUsed'), usageText) }}</span>
        <a-progress
          v-if="usage.quotaMb > 0"
          class="!m-0 w-48"
          :percent="usagePercent"
          size="small"
          :status="usagePercent >= 90 ? 'exception' : 'normal'"
        />
        <span v-else class="text-muted-foreground">
          {{ labelValue($t('system.texts.storageQuota'), $t('system.texts.storageUnlimited')) }}
        </span>
        <span>{{ labelValue($t('system.texts.fileCount'), usage.fileCount) }}</span>
      </div>
      <LargeUploadList
        class="mt-2"
        :items="largeUploads.items"
        @cancel="cancelLargeUpload"
        @remove="largeUploads.remove"
        @resume="largeUploads.resume"
      />
    </template>
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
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
          <a-select
            v-model:value="searchForm.driver"
            allow-clear
            :options="
              ATTACHMENT_DRIVERS.map((value) => ({ label: storageDriverLabel(value), value }))
            "
            :placeholder="$t('system.texts.selectAStorageMethod')"
            style="width: 140px"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.uploadedBy')" data-field="uploader">
          <a-input
            v-model:value="searchForm.uploader"
            allow-clear
            :placeholder="$t('system.texts.enterAnUploader')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.uploadedAt')" data-field="uploadedAt">
          <HistoryRangePicker
            v-model:value="searchForm.uploadedRange"
            :show-time="false"
            value-format="YYYY-MM-DD"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <a-upload
        :before-upload="beforeUpload"
        :custom-request="handleUpload"
        multiple
        :show-upload-list="false"
      >
        <a-button v-access:code="'system:attachment:upload'" :loading="uploading" type="primary">
          {{ $t('system.texts.uploadFile') }}
        </a-button>
      </a-upload>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        delete-access-code="system:attachment:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
      />

      <a-button
        v-access:code="'system:attachment:list'"
        :disabled="batchSelectedIds.length === 0"
        :loading="archiving"
        @click="handleBatchDownload"
      >
        {{ $t('system.texts.downloadSelected') }}
      </a-button>
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="attachment"
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showSizeChanger: true,
        showTotal: listTotal.text,
      }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'preview'">
          <ListThumbnail
            v-if="record.thumbnailUrl"
            preview
            :name="access.canView('name') ? record.name : $t('system.texts.preview')"
            :src="record.thumbnailUrl"
            class="attachment-thumbnail"
          />
          <span v-else class="attachment-ext">
            <span class="truncate" :title="(record.ext || '?').toUpperCase()">{{
              (record.ext || '?').toUpperCase()
            }}</span>
          </span>
        </template>
        <template v-if="column.dataIndex === 'size'">
          {{ formatFileSize(record.size) }}
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'preview',
              label: $t('system.texts.preview'),
              access: 'system:attachment:list',
              visible: Boolean(canPreview(record as AttachmentApi.Item)),
              run: () => openFile(record as AttachmentApi.Item, 'inline'),
            },
            {
              key: 'download',
              label: $t('system.texts.download'),
              access: 'system:attachment:list',
              run: () => openFile(record as AttachmentApi.Item, 'attachment'),
            },
            {
              key: 'references',
              label: $t('system.texts.references'),
              access: 'system:attachment:list',
              run: () => handleReferences(record as AttachmentApi.Item),
            },
            {
              key: 'rename',
              label: $t('system.texts.rename'),
              access: 'system:attachment:rename',
              run: () => handleRename(record as AttachmentApi.Item),
            },
            {
              key: 'delete',
              label: $t('system.texts.delete'),
              access: 'system:attachment:delete',
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>
    <a-modal
      centered
      v-model:open="renameOpen"
      :confirm-loading="renaming"
      :title="$t('system.texts.rename')"
      @ok="handleRenameSubmit"
    >
      <a-form layout="vertical">
        <a-form-item
          :extra="$t('system.texts.renameKeepsExtension')"
          :label="$t('system.texts.fileName')"
          required
        >
          <a-input v-model:value="renameStem" :maxlength="200">
            <template v-if="renameExt" #addonAfter>{{ renameExt }}</template>
          </a-input>
        </a-form-item>
      </a-form>
    </a-modal>
    <a-modal
      v-model:open="referencesOpen"
      :footer="null"
      :title="$t('system.texts.referencesOfArg0', { arg0: referencesFile })"
    >
      <a-spin :spinning="referencesLoading">
        <a-empty
          v-if="!referencesLoading && references.length === 0"
          :description="$t('system.texts.fileNotReferenced')"
        />
        <ul v-else class="attachment-references">
          <li v-for="item in references" :key="`${item.table}.${item.column}`">
            <strong>{{ referenceTableName(item.table) }}</strong>
            <span>{{ $t('system.texts.arg0Items', { arg0: item.count }) }}</span>
            <span class="attachment-reference-ids">{{
              $t('system.texts.referenceIds', { ids: joinList(item.recordIds) })
            }}</span>
          </li>
        </ul>
      </a-spin>
    </a-modal>
  </BusinessDataView>
</template>

<style scoped>
.attachment-thumbnail,
.attachment-ext {
  width: 40px;
  height: 40px;
  vertical-align: middle;
  border-radius: 4px;
}

.attachment-ext {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 11px;
  color: var(--ant-color-text-secondary);
  background: var(--ant-color-fill-tertiary);
}

.attachment-references {
  display: grid;
  gap: 12px;
  padding: 8px 0;
}

.attachment-references li {
  display: grid;
  gap: 4px;
}

.attachment-reference-ids {
  font-size: 12px;
  color: var(--ant-color-text-secondary);
  word-break: break-all;
}
</style>
