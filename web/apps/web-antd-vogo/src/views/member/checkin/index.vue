<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { MemberApi } from '#/api/member/member';
import type { ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { getMemberCheckinListApi } from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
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
  pageSize: 10,
  total: 0,
  showTotal: listTotal.text,
});
const search = reactive({ memberId: '' });
const dateRange = ref<[string, string]>();
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'username',
    title: $t('operations.member.username'),
    width: LIST_WIDTH.account,
  },
  { dataIndex: 'memberId', title: $t('operations.member.memberId'), width: LIST_WIDTH.id },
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
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const times: { createdFrom?: string; createdTo?: string } = {};
    setFilterDateRange(times, 'createdFrom', 'createdTo', applied.value.dateRange);
    const listParams = {
      ...applied.value.search,
      ...buildListFilterParams(applied.value.extraFilters),
      ...times,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getMemberCheckinListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('checkin', listParams, data);

    rows.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getMemberCheckinListApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

const {
  sorting,
  applied,
  refresh,
  search: handleSearch,
} = useListQuery({
  clearSelection: exportSelection.clearSelection,
  filters: () => ({ search, dateRange: dateRange.value, extraFilters }),
  load: loadData,
  pagination,
});

function handleReset() {
  sorting.reset();
  search.memberId = '';
  dateRange.value = undefined;
  resetListFilters(extraFilters);
  handleSearch();
}

onMounted(loadData);

useFieldAccess('member:checkin');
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
          <a-form-item
            :label="$t('operations.member.memberId')"
            data-field="memberId"
            data-field-query
          >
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
        :sorting="sorting"
        sort-resource="memberCheckin"
        :row-selection="exportSelection.rowSelection"
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        @change="
          (page: TablePaginationConfig) => {
            pagination.current = page.current ?? 1;
            pagination.pageSize = page.pageSize ?? pagination.pageSize;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'username'">{{ record.username || '—' }}</template>
        </template>
      </a-table>
    </BusinessDataView>
  </div>
</template>
