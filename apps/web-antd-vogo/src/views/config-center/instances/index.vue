<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { computed, onMounted, reactive, ref, watch } from 'vue';

import {
  getConfigAppsApi,
  getConfigEnvironmentsApi,
  getConfigInstancesApi,
} from '#/api/config-center';
import BusinessDataView from '#/components/business-data-view.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableCellTags from '#/components/table-cell-tags.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useRemoteOptions } from '#/composables/use-remote-options';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { interfaceNow, parseInterfaceTime } from '#/utils/interface-time';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'ConfigCenterInstances' });
const loading = ref(false);
const environments = ref<ConfigCenterApi.Environment[]>([]);
const instances = ref<ConfigCenterApi.Instance[]>([]);
const exportSelection = useTableExportSelection(() => instances.value.map((row) => row.id));
const instanceTotal = ref(0);
const filters = reactive({
  appId: undefined as string | undefined,
  environmentId: undefined as string | undefined,
});
const instanceFilters = reactive({ keyword: '', page: 1, pageSize: 20 });
const listTotal = useListTotal();
const instanceColumns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'appCode',
    title: $t('config-center.common.application'),
    width: 150,
  },
  {
    dataIndex: 'environmentCode',
    title: $t('config-center.common.environment'),
    width: LIST_WIDTH.environment,
  },
  { dataIndex: 'clusterName', title: $t('config-center.common.cluster'), width: 140 },
  { dataIndex: 'dataCenter', title: $t('config-center.common.dataCenter'), width: 130 },
  { dataIndex: 'namespaceName', title: $t('config-center.common.namespace'), width: 150 },
  { dataIndex: 'clientIp', title: $t('config-center.common.clientIp'), width: 180 },
  { dataIndex: 'labels', title: $t('config-center.common.labels'), width: 240 },
  { dataIndex: 'releaseKey', ellipsis: true, title: 'Release Key', width: 210 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'lastSeenAt',
    title: $t('config-center.instances.lastHeartbeat'),
    width: LIST_WIDTH.dateTime,
  },
]);
async function loadInstances() {
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const params = { ...filters, ...instanceFilters, ...applied.value };
    const data = await getConfigInstancesApi(params);
    if (!isCurrent()) return;
    instances.value = data.items;
    instanceTotal.value = data.total;
    listTotal.update(data, (options) =>
      getConfigInstancesApi({ ...params, exactTotal: true }, options),
    );
  } finally {
    if (isCurrent()) loading.value = false;
  }
}
watch(
  () => filters.appId,
  async () => {
    exportSelection.clearSelection();
    filters.environmentId = undefined;
    if (filters.appId) {
      const result = await getConfigEnvironmentsApi(filters.appId);
      environments.value = result.items;
    } else {
      environments.value = [];
    }
    instanceFilters.page = 1;
    await loadInstances();
  },
);
watch(
  () => filters.environmentId,
  () => {
    exportSelection.clearSelection();
    instanceFilters.page = 1;
    loadInstances();
  },
);
const { applied, refresh, apply, beginRequest } = useListQuery({
  clearSelection: exportSelection.clearSelection,
  filters: () => ({ keyword: instanceFilters.keyword }),
  load: loadInstances,
});

function handleSearch() {
  apply();
  instanceFilters.page = 1;
  loadInstances();
}
// 清空应用会连带清空环境并触发重新加载；应用本来就是空的，就在这里直接加载。
function handleReset() {
  instanceFilters.keyword = '';
  apply();
  if (filters.appId) {
    filters.appId = undefined;
    return;
  }
  filters.environmentId = undefined;
  handleSearch();
}
function instanceTableChange(pagination: { current: number; pageSize: number }) {
  instanceFilters.page = pagination.current;
  instanceFilters.pageSize = pagination.pageSize;
  loadInstances();
}
// 应用下拉先列前 200 个，输入关键字再到后端搜：应用多于 200 个时后面的也能选到。
const appSearch = useRemoteOptions(async (keyword) => {
  const result = await getConfigAppsApi({ keyword: keyword || undefined, page: 1, pageSize: 200 });
  return result.items.map((item) => ({ label: `${item.name} · ${item.appId}`, value: item.id }));
});
const appOptions = computed(() => appSearch.optionsWith(filters.appId ? [filters.appId] : []));
function isOnline(lastSeenAt: string) {
  return lastSeenAt ? interfaceNow().diff(parseInterfaceTime(lastSeenAt), 'minute') < 5 : false;
}
onMounted(async () => {
  await Promise.all([appSearch.search(), loadInstances()]);
});
useFieldAccess('config-center:instance');
</script>

<template>
  <BusinessDataView
    :export-selection="exportSelection"
    :title="$t('navigation.ConfigCenterInstances')"
    resource="config-center:instance"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('config-center.common.application')">
          <a-select
            v-model:value="filters.appId"
            allow-clear
            class="w-60"
            :placeholder="$t('config-center.common.allApplications')"
            :filter-option="false"
            :loading="appSearch.loading.value"
            :options="appOptions"
            show-search
            @search="appSearch.search"
          />
        </a-form-item>
        <a-form-item :label="$t('config-center.common.environment')">
          <a-select
            v-model:value="filters.environmentId"
            allow-clear
            class="w-36"
            :placeholder="$t('config-center.common.allEnvironments')"
            :options="environments.map((item) => ({ label: item.code, value: item.id }))"
          />
        </a-form-item>
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input
            v-model:value="instanceFilters.keyword"
            allow-clear
            style="width: 256px; max-width: 100%"
            :placeholder="$t('config-center.instances.searchPlaceholder')"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-table
      :row-selection="exportSelection.rowSelection"
      :columns="instanceColumns"
      :data-source="instances"
      :loading="loading"
      :pagination="{
        current: instanceFilters.page,
        pageSize: instanceFilters.pageSize,
        showSizeChanger: true,
        showTotal: listTotal.text,
        total: instanceTotal,
      }"
      row-key="id"
      size="small"
      :scroll="{ x: 1200 }"
      @change="instanceTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'appCode'">
          <span class="font-mono">
            {{ record.appCode }}
          </span>
        </template>
        <template v-else-if="column.dataIndex === 'dataCenter'">
          {{ record.dataCenter || $t('config-center.common.default') }}
        </template>
        <template v-else-if="column.dataIndex === 'clientIp'">
          <div class="flex min-w-0 items-center gap-2">
            <a-badge
              class="shrink-0"
              :status="isOnline(record.lastSeenAt) ? 'success' : 'default'"
            />
            <span class="min-w-0 truncate font-mono" :title="record.clientIp">{{
              record.clientIp || '-'
            }}</span>
          </div>
        </template>
        <template v-else-if="column.dataIndex === 'labels'">
          <TableCellTags :items="record.labels" empty-text="-" />
        </template>
        <template v-else-if="column.dataIndex === 'releaseKey'">
          <span class="font-mono">
            {{ record.releaseKey }}
          </span>
        </template>
      </template>
    </a-table>
  </BusinessDataView>
</template>
