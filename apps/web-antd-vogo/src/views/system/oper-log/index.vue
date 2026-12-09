<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  cleanOperLogApi,
  deleteOperLogApi,
  getOperLogListApi,
  getOperLogModulesApi,
  type OperLogApi,
} from '#/api/system/oper-log';
import { createExportTaskApi } from '#/api/system/operations';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { getInclusiveFilterRange } from '#/utils/list-filters';
import { labelValue } from '#/utils/list-text';

defineOptions({ name: 'OperLogManagement' });

const loading = ref(false);
const dataSource = ref<OperLogApi.Item[]>([]);
const detailOpen = ref(false);
const detailRecord = ref<OperLogApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const moduleOptions = ref<OperLogApi.ModuleOption[]>([]);
const searchForm = reactive({
  module: undefined as string | undefined,
  target: '',
  username: '',
  status: undefined as number | undefined,
  dateRange: undefined as [string, string] | undefined,
});

const columns = computed(() => [
  { dataIndex: 'title', title: $t('system.texts.operationModule'), width: 140 },
  { dataIndex: 'method', title: $t('system.texts.requestMethod'), width: 100 },
  { dataIndex: 'url', title: $t('system.texts.requestUrl'), ellipsis: true, width: 320 },
  { dataIndex: 'username', title: $t('system.texts.operator'), width: 120 },
  { dataIndex: 'ip', title: $t('system.texts.operationIp'), width: 140 },
  { dataIndex: 'duration', title: $t('system.texts.durationMs'), width: 100 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 80 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('system.texts.operationTime'),
    width: 180,
  },
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 120 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<OperLogApi.Item>({
  deleteRequest: deleteOperLogApi,
  onSuccess: loadData,
});

const router = useRouter();
const { hasAccessByCodes } = useAccess();
const canExport = computed(
  () => hasAccessByCodes(['system:export:create']) && hasAccessByCodes(['monitor:oper-log:list']),
);
const exporting = ref(false);

// 按当前筛选条件创建异步导出，完成后会收到站内信。
async function handleExport() {
  exporting.value = true;
  try {
    const [beginTime, endTime] = getInclusiveFilterRange(searchForm.dateRange) || [];
    await createExportTaskApi('oper_log', {
      beginTime,
      endTime,
      module: searchForm.module,
      target: searchForm.target.trim() || undefined,
      status: searchForm.status,
      username: searchForm.username || undefined,
    });
    message.success($t('operations.export.createdHint'));
    await router.push('/system/export-task');
  } finally {
    exporting.value = false;
  }
}

async function loadData() {
  loading.value = true;
  try {
    const [beginTime, endTime] = getInclusiveFilterRange(searchForm.dateRange) || [];
    const data = await getOperLogListApi({
      beginTime,
      endTime,
      page: pagination.current,
      module: searchForm.module,
      target: searchForm.target.trim() || undefined,
      pageSize: pagination.pageSize,
      status: searchForm.status,
      username: searchForm.username || undefined,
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
  searchForm.module = undefined;
  searchForm.target = '';
  searchForm.username = '';
  searchForm.status = undefined;
  searchForm.dateRange = undefined;
  pagination.current = 1;
  loadData();
}

// 变更前后是一段 JSON，缩进后便于对比；解析不了时原样显示。
function formatChangeDetail(text: string) {
  try {
    return JSON.stringify(JSON.parse(text), null, 2);
  } catch {
    return text;
  }
}

function handleDetail(record: OperLogApi.Item) {
  detailRecord.value = record;
  detailOpen.value = true;
}

function handleDelete(record: OperLogApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteThisOperationLog'),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteOperLogApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

function handleClean() {
  Modal.confirm({
    content: $t('system.texts.clearAllOperationLogsThisActionCannotBeUndone'),
    title: $t('system.texts.confirmClear'),
    async onOk() {
      await cleanOperLogApi();
      clearBatchSelection();
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

// 模块列表取不到时（请求层已提示错误）下拉框为空，日志列表照常可用。
async function loadModules() {
  try {
    moduleOptions.value = (await getOperLogModulesApi()).items;
  } catch {
    moduleOptions.value = [];
  }
}

onMounted(() => {
  loadData();
  void loadModules();
});
</script>

<template>
  <BusinessDataView :title="$t('system.texts.operationLogs')">
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('system.texts.operationModule')">
          <a-select
            v-model:value="searchForm.module"
            data-test="oper-log-module-filter"
            :options="moduleOptions"
            :style="{ width: '200px' }"
            allow-clear
            option-filter-prop="label"
            :placeholder="$t('system.texts.select')"
            show-search
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.operationTarget')">
          <a-input
            v-model:value="searchForm.target"
            allow-clear
            data-test="oper-log-target-filter"
            :placeholder="$t('system.texts.enterAnOperationTarget')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.operator')">
          <a-input
            v-model:value="searchForm.username"
            allow-clear
            :placeholder="$t('system.texts.enterAnOperator')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.status')">
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('system.texts.select')"
          >
            <a-select-option :value="1">{{ $t('system.texts.succeeded') }}</a-select-option>
            <a-select-option :value="2">{{ $t('system.texts.failed') }}</a-select-option>
            <a-select-option :value="3">{{ $t('system.texts.auditPending') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('system.texts.operationTime')">
          <HistoryRangePicker v-model:value="searchForm.dateRange" />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" html-type="submit">{{ $t('common.search') }}</a-button>
          <a-button class="ml-2" @click="handleReset">{{ $t('common.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <TableBatchActions
        allow-delete
        delete-access-code="monitor:oper-log:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
      />
      <a-button v-if="canExport" :loading="exporting" @click="handleExport">
        {{ $t('operations.common.exportAll') }}
      </a-button>
      <a-button v-access:code="'monitor:oper-log:clean'" danger type="primary" @click="handleClean">
        {{ $t('system.texts.clearLogs') }}
      </a-button>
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
        showTotal: (total: number) => $t('system.texts.arg0Items', { arg0: total }),
      }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'status'">
          <a-tag :color="record.status === 3 ? 'orange' : record.status === 1 ? 'green' : 'red'">
            {{
              record.status === 3
                ? $t('system.texts.auditPending')
                : record.status === 1
                  ? $t('system.texts.succeeded')
                  : $t('system.texts.failed')
            }}
          </a-tag>
        </template>
        <template v-if="column.key === 'action'">
          <a-button size="small" type="link" @click="handleDetail(record)">
            {{ $t('system.texts.details') }}
          </a-button>
          <a-button
            v-access:code="'monitor:oper-log:delete'"
            danger
            size="small"
            type="link"
            :disabled="record.status === 3"
            @click="handleDelete(record)"
          >
            {{ $t('system.texts.delete') }}
          </a-button>
        </template>
      </template>
    </a-table>

    <a-modal
      v-model:open="detailOpen"
      :footer="null"
      :title="$t('system.texts.operationLogDetails')"
      width="700px"
    >
      <a-descriptions v-if="detailRecord" :column="2" bordered size="small">
        <a-descriptions-item :label="$t('system.texts.operationModule')">
          {{ detailRecord.title }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.requestMethod')">
          {{ detailRecord.method }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.requestUrl')" :span="2">
          {{ detailRecord.url }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.operator')">
          {{ detailRecord.username }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.operationIp')">
          {{ detailRecord.ip }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.operationStatus')">
          <a-tag
            :color="
              detailRecord.status === 3 ? 'orange' : detailRecord.status === 1 ? 'green' : 'red'
            "
          >
            {{
              detailRecord.status === 3
                ? $t('system.texts.auditPending')
                : detailRecord.status === 1
                  ? $t('system.texts.succeeded')
                  : $t('system.texts.failed')
            }}
          </a-tag>
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.duration')">
          {{ detailRecord.duration }}ms
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.operationTime')" :span="2">
          {{ formatDateTime(detailRecord.createdAt) }}
        </a-descriptions-item>
        <a-descriptions-item
          v-if="detailRecord.targetIds.length > 0"
          :label="$t('system.texts.operationTarget')"
          :span="2"
        >
          <span data-test="oper-log-target">
            {{ labelValue(detailRecord.targetType, detailRecord.targetIds.join(', ')) }}
          </span>
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.traceId')" :span="2">
          {{ detailRecord.traceId || '\u2014' }}
        </a-descriptions-item>
        <a-descriptions-item label="User-Agent" :span="2">
          {{ detailRecord.userAgent }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.requestParameters')" :span="2">
          <div style="max-height: 200px; overflow: auto; white-space: pre-wrap">
            {{ detailRecord.requestBody }}
          </div>
        </a-descriptions-item>
        <a-descriptions-item
          v-if="detailRecord.changeDetail"
          :label="$t('system.texts.changeDetail')"
          :span="2"
        >
          <pre
            class="m-0"
            data-test="oper-log-change-detail"
            style="max-height: 320px; overflow: auto; white-space: pre-wrap"
            >{{ formatChangeDetail(detailRecord.changeDetail) }}</pre>
        </a-descriptions-item>
        <a-descriptions-item :label="$t('system.texts.responseResult')" :span="2">
          <div style="max-height: 200px; overflow: auto; white-space: pre-wrap">
            {{
              ['GET', 'HEAD'].includes(detailRecord.method)
                ? $t('system.texts.readResponseNotStored')
                : detailRecord.responseBody
            }}
          </div>
        </a-descriptions-item>
      </a-descriptions>
    </a-modal>
  </BusinessDataView>
</template>
