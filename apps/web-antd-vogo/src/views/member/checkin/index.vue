<script lang="ts" setup>
import type { MemberApi } from '#/api/member/member';
import type { ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { getMemberCheckinListApi } from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { buildListFilterParams, resetListFilters, setFilterDateRange } from '#/utils/list-filters';

defineOptions({ name: 'TenantMemberCheckin' });
const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('memberCheckin').filter(
    (field) => !field.key.startsWith('filter.createdAt.'),
  ),
);
const loading = ref(false);
const rows = ref<MemberApi.CheckinItem[]>([]);
const exportSelection = useTableExportSelection(() => rows.value.map((row) => row.id));
const listTotal = useListTotal();
const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
  showTotal: listTotal.text,
});
const search = reactive({ memberId: '' });
const dateRange = ref<[string, string]>();
const columns = computed(() => [
  {
    fixed: 'left' as const,
    ellipsis: true,
    key: 'memberInfo',
    title: $t('member.list.memberInfo'),
    width: 260,
  },
  { dataIndex: 'checkinDate', title: $t('operations.member.checkinDate'), width: 140 },
  {
    align: 'right' as const,
    dataIndex: 'rewardPoints',
    title: $t('operations.member.rewardPoints'),
    width: 140,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('operations.member.checkinAt'),
    width: LIST_WIDTH.dateTime,
  },
]);

async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const times: { createdFrom?: string; createdTo?: string } = {};
    setFilterDateRange(times, 'createdFrom', 'createdTo', applied.value.dateRange);
    const listParams = {
      ...applied.value.search,
      ...buildListFilterParams(applied.value.extraFilters),
      ...times,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getMemberCheckinListApi(listParams);
    if (!isCurrent()) return;
    setListExport('checkin', listParams, data);

    rows.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getMemberCheckinListApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

const {
  applied,
  beginRequest,
  refresh,
  search: handleSearch,
} = useListQuery({
  clearSelection: exportSelection.clearSelection,
  filters: () => ({ search, dateRange: dateRange.value, extraFilters }),
  load: loadData,
  pagination,
});

function handleReset() {
  search.memberId = '';
  dateRange.value = undefined;
  resetListFilters(extraFilters);
  handleSearch();
}

onMounted(loadData);
</script>

<template>
  <div class="h-full" v-access:code="'member:checkin:list'">
    <BusinessDataView
      :export-selection="exportSelection"
      :list-export="listExport"
      :title="$t('operations.member.checkinTitle')"
    >
      <template #search>
        <a-form layout="inline" @submit.prevent="handleSearch">
          <a-form-item :label="$t('operations.member.memberId')">
            <a-input
              v-model:value="search.memberId"
              :placeholder="$t('operations.member.memberId')"
              allow-clear
            />
          </a-form-item>
          <a-form-item :label="$t('operations.member.checkinAt')">
            <HistoryRangePicker
              v-model:value="dateRange"
              :aria-label="$t('operations.member.checkinAt')"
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
      <a-table
        :row-selection="exportSelection.rowSelection"
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        @change="
          (page: any) => {
            pagination.current = page.current || 1;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'memberInfo'">
            <div class="truncate" :title="record.username">{{ record.username || '—' }}</div>
            <div class="truncate font-mono text-xs text-gray-500">{{ record.memberId }}</div>
          </template>
        </template>
      </a-table>
    </BusinessDataView>
  </div>
</template>
