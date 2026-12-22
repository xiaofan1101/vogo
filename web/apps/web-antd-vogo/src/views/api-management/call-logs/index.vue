<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { APICallLog, APICallLogParams, APICallResult, APIOption } from '#/api/open-api';

import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import { useAccess } from '@vben/access';

import { getAPIAppsApi, getAPICallLogsApi, getManagedAPIsApi } from '#/api/open-api';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { getInclusiveFilterRange } from '#/utils/list-filters';

import { CALL_REASONS, CALL_RESULTS, callResultColor } from './call-log';

defineOptions({ name: 'APICallLogs' });
const { hasAccessByCodes } = useAccess();
const t = (key: string) => $t(`api-management.${key}`);
const route = useRoute();
const loading = ref(false);
const rows = ref<APICallLog[]>([]);
const apiNames = ref<Record<string, string>>({});
const appOptions = ref<APIOption[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const listTotal = useListTotal();
const searchForm = reactive({
  apiCode: undefined as string | undefined,
  appId: undefined as string | undefined,
  clientIp: '',
  dateRange: undefined as [string, string] | undefined,
  reason: undefined as string | undefined,
  result: undefined as APICallResult | undefined,
  traceId: '',
});
const initialSearch = { ...searchForm };
const canListApps = computed(() => hasAccessByCodes(['open-api:app:list']));
const apiOptions = computed(() =>
  Object.entries(apiNames.value).map(([code, name]) => ({ label: name, value: code })),
);
let loadVersion = 0;

const columns = computed(() => [
  { dataIndex: 'appName', ellipsis: true, fixed: 'left' as const, title: t('appName'), width: 180 },
  { dataIndex: 'apiCode', ellipsis: true, title: t('apiName'), width: 200 },
  { dataIndex: 'result', title: t('callResult'), width: 110 },
  { dataIndex: 'reason', title: t('denyReason'), width: 200 },
  { dataIndex: 'httpStatus', title: t('httpStatus'), width: 100 },
  { dataIndex: 'durationMs', title: t('durationMs'), width: 110 },
  { dataIndex: 'clientIp', title: t('clientIp'), width: LIST_WIDTH.ip },
  { dataIndex: 'tokenKey', title: t('tokenId'), width: 275 },
  { dataIndex: 'traceId', ellipsis: true, title: t('traceId'), width: 220 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: t('calledAt'),
    width: LIST_WIDTH.dateTime,
  },
]);

function listParams(): APICallLogParams {
  const filters = applied.value.searchForm;
  const [from, to] = getInclusiveFilterRange(filters.dateRange) || [];
  return {
    apiCode: filters.apiCode,
    appId: filters.appId,
    clientIp: filters.clientIp.trim() || undefined,
    from,
    page: pagination.current,
    pageSize: pagination.pageSize,
    reason: filters.reason,
    result: filters.result,
    to,
    traceId: filters.traceId.trim() || undefined,
  };
}

async function load() {
  const version = ++loadVersion;
  loading.value = true;
  try {
    const params = listParams();
    const result = await getAPICallLogsApi(params);
    if (version !== loadVersion) return;
    rows.value = result.items;
    pagination.total = result.total;
    listTotal.update(result, (options) =>
      getAPICallLogsApi({ ...params, exactTotal: true }, options),
    );
  } finally {
    if (version === loadVersion) loading.value = false;
  }
}
const { applied, refresh, search } = useListQuery({
  clearSelection: () => {},
  filters: () => ({ searchForm }),
  load,
  pagination,
});
function handleTableChange(pag: TablePaginationConfig) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  void load();
}
function reset() {
  Object.assign(searchForm, initialSearch);
  search();
}
async function searchApps(keyword = '') {
  if (!canListApps.value) return;
  const result = await getAPIAppsApi({ keyword: keyword || undefined, page: 1, pageSize: 20 });
  appOptions.value = result.items.map((app) => ({ id: app.id, name: app.name }));
}
async function loadAPINames() {
  if (!hasAccessByCodes(['open-api:api:list'])) return;
  const { items } = await getManagedAPIsApi();
  apiNames.value = Object.fromEntries(items.map((api) => [api.code, api.name]));
}
// 从应用详情「查看调用日志」进来时带 appId，只看这个应用。
function applyRouteApp() {
  const appId = route.query.appId;
  if (typeof appId !== 'string' || !appId) return false;
  searchForm.appId = appId;
  const appName = route.query.appName;
  if (typeof appName === 'string' && !appOptions.value.some((app) => app.id === appId)) {
    appOptions.value = [{ id: appId, name: appName }, ...appOptions.value];
  }
  search();
  return true;
}
onMounted(() => {
  void loadAPINames();
  void searchApps();
  if (!applyRouteApp()) void load();
});
watch(
  () => route.query.appId,
  () => {
    if (route.path === '/api-management/logs') applyRouteApp();
  },
);
</script>

<template>
  <BusinessDataView :title="$t('navigation.APICallLogs')">
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="t('calledAt')">
          <HistoryRangePicker v-model:value="searchForm.dateRange" />
        </a-form-item>
        <a-form-item v-if="canListApps || searchForm.appId" :label="t('appName')">
          <a-select
            v-model:value="searchForm.appId"
            allow-clear
            show-search
            :filter-option="false"
            :options="appOptions.map((app) => ({ label: app.name, value: app.id }))"
            style="width: 200px"
            @search="searchApps"
          />
        </a-form-item>
        <a-form-item :label="t('apiName')">
          <a-select
            v-if="apiOptions.length"
            v-model:value="searchForm.apiCode"
            allow-clear
            show-search
            option-filter-prop="label"
            :options="apiOptions"
            style="width: 200px"
          />
          <a-input v-else v-model:value="searchForm.apiCode" allow-clear dir="ltr" />
        </a-form-item>
        <a-form-item :label="t('callResult')">
          <a-select v-model:value="searchForm.result" allow-clear style="width: 130px">
            <a-select-option v-for="result in CALL_RESULTS" :key="result" :value="result">
              {{ t(`callResults.${result}`) }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="t('denyReason')">
          <a-select v-model:value="searchForm.reason" allow-clear style="width: 200px">
            <a-select-option v-for="reason in CALL_REASONS" :key="reason" :value="reason">
              {{ t(`denyReasons.${reason}`) }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="t('clientIp')">
          <a-input v-model:value="searchForm.clientIp" allow-clear dir="ltr" :maxlength="64" />
        </a-form-item>
        <a-form-item :label="t('traceId')">
          <a-input v-model:value="searchForm.traceId" allow-clear dir="ltr" :maxlength="128" />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-alert class="mb-3" type="info" show-icon :message="t('callLogHelp')" />
    <a-table
      :columns="columns"
      :data-source="rows"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showTotal: listTotal.text,
      }"
      row-key="id"
      :scroll="{ x: 'max-content' }"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'apiCode'">
          {{ apiNames[record.apiCode] || record.apiCode }}
        </template>
        <template v-else-if="column.dataIndex === 'result'">
          <a-tag :color="callResultColor(record.result)">
            {{ t(`callResults.${record.result}`) }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'reason'">
          {{ record.reason ? t(`denyReasons.${record.reason}`) : '—' }}
        </template>
        <template v-else-if="column.dataIndex === 'clientIp' || column.dataIndex === 'traceId'">
          <span dir="ltr">{{ record[column.dataIndex] || '—' }}</span>
        </template>
        <template v-else-if="column.dataIndex === 'tokenKey'">
          <code v-if="record.tokenKey" dir="ltr">{{ record.tokenKey }}</code>
          <span v-else>{{ t('publicCall') }}</span>
        </template>
      </template>
    </a-table>
  </BusinessDataView>
</template>
