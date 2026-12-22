<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { OperLogApi } from '#/api/system/oper-log';

import { computed, onMounted, reactive, ref } from 'vue';

import { formatDateTime } from '@vben/utils';

import { getOperLogListApi, getOperLogModulesApi } from '#/api/system/oper-log';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { getInclusiveFilterRange } from '#/utils/list-filters';
import { labelValue } from '#/utils/list-text';

defineOptions({ name: 'OperLogManagement' });
useFieldAccess('security:oper-log');
const { listExport, setListExport } = useListExport();
const loading = ref(false);
const dataSource = ref<OperLogApi.Item[]>([]);
const exportSelection = useTableExportSelection(() => dataSource.value.map((row) => row.id));
const detailOpen = ref(false);
const detailRecord = ref<OperLogApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const listTotal = useListTotal();
const moduleOptions = ref<OperLogApi.ModuleOption[]>([]);
const searchForm = reactive({
  module: undefined as string | undefined,
  target: '',
  username: '',
  status: undefined as number | undefined,
  dateRange: undefined as [string, string] | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'title',
    title: $t('system.texts.operationModule'),
    width: 180,
  },
  { dataIndex: 'method', title: $t('system.texts.requestMethod'), width: 130 },
  { dataIndex: 'url', title: $t('system.texts.requestUrl'), ellipsis: true, width: 320 },
  { dataIndex: 'username', title: $t('system.texts.operator'), width: LIST_WIDTH.username },
  { dataIndex: 'ip', title: $t('system.texts.operationIp'), width: LIST_WIDTH.ip },
  {
    align: 'right' as const,
    dataIndex: 'duration',
    title: $t('system.texts.durationMs'),
    width: 120,
  },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('system.texts.operationTime'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(1),
]);

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const [beginTime, endTime] = getInclusiveFilterRange(applied.value.dateRange) || [];
    const listParams = {
      beginTime,
      endTime,
      ...sorting.params,
      page: pagination.current,
      module: applied.value.module,
      target: applied.value.target.trim() || undefined,
      pageSize: pagination.pageSize,
      status: applied.value.status,
      username: applied.value.username || undefined,
    };
    const data = await getOperLogListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('oper_log', listParams, data);

    dataSource.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getOperLogListApi({ ...listParams, exactTotal: true }, options),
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
  clearSelection: exportSelection.clearSelection,
  filters: () => searchForm,
  load: loadData,
  pagination,
});

function handleReset() {
  sorting.reset();
  searchForm.module = undefined;
  searchForm.target = '';
  searchForm.username = '';
  searchForm.status = undefined;
  searchForm.dateRange = undefined;
  handleSearch();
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

// 模块列表取不到时（请求层已提示错误）下拉框为空，日志列表照常可用。
async function loadModules() {
  try {
    const result = await getOperLogModulesApi();
    moduleOptions.value = result.items;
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
  <BusinessDataView
    :export-selection="exportSelection"
    :list-export="listExport"
    :title="$t('system.texts.operationLogs')"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item
          data-field-query
          data-field="title"
          :label="$t('system.texts.operationModule')"
        >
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
        <a-form-item
          data-field-query
          data-field="targetIds"
          :label="$t('system.texts.operationTarget')"
        >
          <a-input
            v-model:value="searchForm.target"
            allow-clear
            data-test="oper-log-target-filter"
            :placeholder="$t('system.texts.enterAnOperationTarget')"
          />
        </a-form-item>
        <a-form-item data-field-query data-field="username" :label="$t('system.texts.operator')">
          <a-input
            v-model:value="searchForm.username"
            allow-clear
            :placeholder="$t('system.texts.enterAnOperator')"
          />
        </a-form-item>
        <a-form-item data-field-query data-field="status" :label="$t('system.texts.status')">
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
        <a-form-item
          data-field-query
          data-field="createdAt"
          :label="$t('system.texts.operationTime')"
        >
          <HistoryRangePicker v-model:value="searchForm.dateRange" />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>

    <a-table
      :sorting="sorting"
      sort-resource="operLog"
      :row-selection="exportSelection.rowSelection"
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
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'handleDetail',
              label: $t('system.texts.details'),
              run: () => handleDetail(record),
            },
          ]"
        />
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
            dir="ltr"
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
