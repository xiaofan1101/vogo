<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { DeliveryStatus } from '#/api/notification-center';
import type { NoticeApi } from '#/api/notification-center/notice';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import {
  deleteNoticeApi,
  getNoticeListApi,
  previewNoticePublishApi,
  previewNoticeResendApi,
  resendNoticeApi,
  setNoticeStatusApi,
} from '#/api/notification-center/notice';
import BusinessDataView from '#/components/business-data-view.vue';
import DictSelect from '#/components/dict-select.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';

import NoticeEdit from './notice-edit.vue';
import { confirmNoticeSend, previewSendCount } from './notice-send-confirm';

defineOptions({ name: 'NoticeManagement' });
const { listExport, setListExport } = useListExport();
const { hasAccessByCodes } = useAccess();
// 启用、停用和修改已启用的公告都要求“启停通知公告”权限：没有权限时已启用的公告不能编辑。
const canChangeStatus = computed(() => hasAccessByCodes(['system:notice:status']));
const canSendExternal = computed(() => hasAccessByCodes(['notification:send']));
const canViewDeliveries = computed(() => hasAccessByCodes(['notification:delivery:list']));
const router = useRouter();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('notice', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  {
    key: 'targetType',
    label: $t('listFilter.targetType'),
    kind: 'select',
    options: [
      { label: $t('listFilter.allUsers'), value: 'all' },
      { label: $t('listFilter.selectedUsers'), value: 'users' },
      { label: $t('listFilter.selectedDepts'), value: 'depts' },
      { label: $t('listFilter.selectedRoles'), value: 'roles' },
    ],
  },
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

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

/** 投递结果按这个顺序显示，只列出有记录的状态。 */
const deliveryStatusColors: [DeliveryStatus, string][] = [
  ['sent', 'green'],
  ['failed', 'red'],
  ['unknown', 'orange'],
  ['cancelled', 'default'],
  ['sending', 'blue'],
  ['queued', 'blue'],
];

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'title',
    ellipsis: true,
    title: $t('system.texts.title'),
    width: 280,
  },
  { dataIndex: 'type', title: $t('system.texts.type'), width: 100 },
  {
    dataIndex: 'publishedAt',
    title: $t('notification-center.publishedAt'),
    width: LIST_WIDTH.dateTime,
  },
  {
    align: 'right' as const,
    dataIndex: 'recipientCount',
    title: $t('notification-center.recipientCount'),
    width: 110,
  },
  {
    align: 'right' as const,
    dataIndex: 'readCount',
    title: $t('notification-center.readCount'),
    width: 110,
  },
  ...(canViewDeliveries.value
    ? [
        {
          dataIndex: 'deliveryCounts',
          title: $t('notification-center.deliveryCounts'),
          width: 300,
        },
      ]
    : []),
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
  ...createAuditColumns(),
  createActionColumn(3),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchStatus,
  allSelected,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<NoticeApi.Item>({
  deleteRequest: deleteNoticeApi,
  statusRequest: (ids) => setNoticeStatusApi(ids, 2),
  onSuccess: loadData,
});

async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.searchForm.status,
      title: applied.value.searchForm.title || undefined,
      type: applied.value.searchForm.type,
    };
    const data = await getNoticeListApi(listParams);
    if (!isCurrent()) return;
    setListExport('notice', listParams, data);

    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

function handleTableChange(pag: TablePaginationConfig) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  loadData();
}

const {
  applied,
  beginRequest,
  refresh,
  search: handleSearch,
} = useListQuery({
  filters: () => ({ searchForm, extraFilters }),
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

function handleReset() {
  resetListFilters(extraFilters);
  searchForm.title = '';
  searchForm.type = undefined;
  searchForm.status = undefined;
  handleSearch();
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
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function handleStatusChange(record: NoticeApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  const change = () => setNoticeStatusApi([record.id], status);
  try {
    // 首次启用就是发布，会群发，先写明发给多少人、发到哪里；发布过的重新启用不再群发，直接启用。
    if (checked && !record.publishedAt) {
      const published = await confirmNoticeSend(
        'publish',
        record.title,
        await previewNoticePublishApi({ id: record.id }),
        change,
      );
      if (!published) return;
    } else {
      await change();
    }
    clearBatchSelection();
    message.success($t('system.texts.operationSuccessful'));
    await loadData();
  } catch {
    // Restore the previous status.
  }
}

/** 已启用（也就发布过）并且选了外部渠道的公告才能补发。 */
function canResend(record: NoticeApi.Item) {
  return (
    canChangeStatus.value &&
    canSendExternal.value &&
    record.status === 1 &&
    (record.deliverySettings?.channels?.length ?? 0) > 1
  );
}

async function handleResend(record: NoticeApi.Item) {
  const preview = await previewNoticeResendApi(record.id);
  if (previewSendCount(preview) === 0) {
    message.info($t('notification-center.resendNothing'));
    return;
  }
  const resent = await confirmNoticeSend('resend', record.title, preview, async () => {
    const { sendCount } = await resendNoticeApi(record.id);
    message.success($t('notification-center.resent', { count: sendCount }));
  });
  if (resent) await loadData();
}

function viewDeliveries(record: NoticeApi.Item, status: DeliveryStatus) {
  void router.push({
    path: '/notification-center/deliveries/notifications',
    query: { noticeId: record.id, status },
  });
}

function handleSuccess() {
  void refresh();
}

onMounted(() => {
  loadData();
});

useFieldAccess('system:notice');
</script>

<template>
  <BusinessDataView
    :list-export="listExport"
    :title="$t('navigation.NoticeManagement')"
    resource="system:notice"
    @restored="loadData"
    @open-deleted="clearBatchSelection"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('system.texts.title')" data-field="title" data-field-query>
          <a-input
            v-model:value="searchForm.title"
            allow-clear
            :placeholder="$t('system.texts.enterATitle')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.type')" data-field="type" data-field-query>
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
        <a-form-item :label="$t('system.texts.status')" data-field="status" data-field-query>
          <DictSelect
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('system.texts.select')"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item>
          <ListMoreFilters
            :model-value="extraFilters"
            :fields="completeFilterFields"
            @search="handleSearch"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <ListCreateButton @click="handleAdd">
        {{ $t('system.texts.addAnnouncement') }}
      </ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        delete-access-code="system:notice:delete"
        :busy="loading"
        :allow-disable="canChangeStatus"
        :disable-disabled="!allSelected((row) => row.status === 1)"
        @disable="handleBatchStatus(false)"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
      />
    </template>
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
        <template v-if="column.dataIndex === 'publishedAt'">
          <template v-if="record.publishedAt">
            {{ renderDateTimeCell({ text: record.publishedAt }) }}
          </template>
          <a-tag v-else>{{ $t('notification-center.draft') }}</a-tag>
        </template>
        <template v-if="['readCount', 'recipientCount'].includes(String(column.dataIndex))">
          {{ record.publishedAt ? record[String(column.dataIndex)] : '' }}
        </template>
        <div v-if="column.dataIndex === 'deliveryCounts'" class="flex flex-wrap gap-1">
          <template v-for="[status, color] in deliveryStatusColors" :key="status">
            <button
              v-if="record.deliveryCounts?.[status]"
              type="button"
              :title="$t('notification-center.viewDeliveries')"
              @click="viewDeliveries(record, status)"
            >
              <a-tag :color="color" class="me-0 cursor-pointer">
                {{ $t(`notification-center.${status}`) }} {{ record.deliveryCounts[status] }}
              </a-tag>
            </button>
          </template>
        </div>
        <template v-if="column.dataIndex === 'status'">
          <TableStatusSwitch
            :checked="record.status === 1"
            :disabled="!canChangeStatus"
            :request="(checked: boolean) => handleStatusChange(record, checked)"
          />
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'handleEdit',
              label: $t('system.texts.edit'),
              visible: Boolean(record.status !== 1 || canChangeStatus),
              run: () => handleEdit(record),
            },
            {
              key: 'handleResend',
              label: $t('notification-center.resend'),
              visible: canResend(record),
              run: () => handleResend(record),
            },
            {
              key: 'handleDelete',
              label: $t('system.texts.delete'),
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>

    <NoticeEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </BusinessDataView>
</template>
