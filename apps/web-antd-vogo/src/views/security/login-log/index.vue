<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { LoginLogApi } from '#/api/system/login-log';

import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import { useAccess } from '@vben/access';

import { getLoginLogListApi } from '#/api/system/login-log';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { getInclusiveFilterRange } from '#/utils/list-filters';

import { alertColors, alertOptions } from '../alert-reason';

defineOptions({ name: 'LoginLogManagement' });
const { hasAccessByCodes } = useAccess();
const { canView, ready } = useFieldAccess('security:login-log');
const canViewReason = computed(
  () => ready.value && hasAccessByCodes(['security:admin-alert:list']) && canView('alertReason'),
);
const { listExport, setListExport } = useListExport();
const loading = ref(false);
const dataSource = ref<LoginLogApi.Item[]>([]);
const exportSelection = useTableExportSelection(() => dataSource.value.map((row) => row.id));
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const listTotal = useListTotal();
const searchForm = reactive({
  alertReason: undefined as LoginLogApi.Reason | undefined,
  username: '',
  ip: '',
  status: undefined as number | undefined,
  dateRange: undefined as [string, string] | undefined,
});

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'username',
    ellipsis: true,
    title: $t('system.texts.userName'),
    width: LIST_WIDTH.username,
  },
  ...(canViewReason.value
    ? [{ dataIndex: 'alertReason', title: $t('security.center.reason'), width: 180 }]
    : []),
  { dataIndex: 'ip', title: $t('system.texts.loginIp'), width: LIST_WIDTH.ip },
  { dataIndex: 'location', ellipsis: true, title: $t('system.texts.loginLocation'), width: 160 },
  { dataIndex: 'browser', ellipsis: true, title: $t('system.texts.browser'), width: 140 },
  { dataIndex: 'os', ellipsis: true, title: $t('system.texts.operatingSystem'), width: 140 },
  { dataIndex: 'msg', title: $t('system.texts.message'), ellipsis: true, width: 260 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'loginTime',
    title: $t('system.texts.loginTime'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
]);

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const [beginTime, endTime] = getInclusiveFilterRange(applied.value.dateRange) || [];
    const listParams = {
      alertReason: canViewReason.value ? applied.value.alertReason : undefined,
      beginTime,
      endTime,
      ip: applied.value.ip || undefined,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.status,
      username: applied.value.username || undefined,
    };
    const data = await getLoginLogListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('login_log', listParams, data);

    dataSource.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getLoginLogListApi({ ...listParams, exactTotal: true }, options),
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

watch(canViewReason, (allowed, previous) => {
  if (!previous || allowed) return;
  searchForm.alertReason = undefined;
  listExport.value = undefined;
  dataSource.value = [];
  applied.value = { ...applied.value, alertReason: undefined };
  pagination.current = 1;
  void refresh();
});

function handleReset() {
  sorting.reset();
  searchForm.username = '';
  searchForm.ip = '';
  searchForm.status = undefined;
  searchForm.alertReason = undefined;
  searchForm.dateRange = undefined;
  handleSearch();
}

const route = useRoute();
function applyAccount() {
  const value = route.query.account;
  if (typeof value === 'string' && value) {
    searchForm.username = value;
    handleSearch();
    return true;
  }
  return false;
}
onMounted(() => {
  if (!applyAccount()) void loadData();
});
watch(
  () => route.query.account,
  () => {
    if (route.path === '/security/login-log') applyAccount();
  },
);
</script>

<template>
  <BusinessDataView
    :export-selection="exportSelection"
    :list-export="listExport"
    :title="$t('system.texts.loginLogs')"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item data-field-query data-field="username" :label="$t('system.texts.userName')">
          <a-input
            v-model:value="searchForm.username"
            allow-clear
            :placeholder="$t('system.texts.enterAUserName')"
          />
        </a-form-item>
        <a-form-item data-field-query data-field="ip" :label="$t('system.texts.loginIp')">
          <a-input
            v-model:value="searchForm.ip"
            allow-clear
            :placeholder="$t('system.texts.enterALoginIp')"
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
          </a-select>
        </a-form-item>
        <a-form-item
          v-if="canViewReason"
          data-field-query
          data-field="alertReason"
          :label="$t('security.center.reason')"
        >
          <a-select
            v-model:value="searchForm.alertReason"
            :options="alertOptions()"
            :style="{ width: '170px' }"
            allow-clear
            :placeholder="$t('system.texts.select')"
          />
        </a-form-item>
        <a-form-item data-field-query data-field="loginTime" :label="$t('system.texts.loginTime')">
          <HistoryRangePicker v-model:value="searchForm.dateRange" />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>

    <a-table
      :sorting="sorting"
      sort-resource="loginLog"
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
        <template v-if="column.dataIndex === 'alertReason'">
          <a-tag
            v-if="record.alertReason"
            class="max-w-full truncate align-middle"
            :title="$t(`security.center.${record.alertReason}`)"
            :color="alertColors[record.alertReason as LoginLogApi.Reason]"
            >{{ $t(`security.center.${record.alertReason}`) }}</a-tag
          >
          <span v-else>—</span>
        </template>
        <template v-else-if="column.dataIndex === 'status'">
          <a-tag :color="record.status === 1 ? 'green' : 'red'">
            {{ record.status === 1 ? $t('system.texts.succeeded') : $t('system.texts.failed') }}
          </a-tag>
        </template>
      </template>
    </a-table>
  </BusinessDataView>
</template>
