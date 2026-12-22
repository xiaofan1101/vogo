<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { MemberApi } from '#/api/member/member';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { getMemberPointsLogApi } from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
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
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';

import { pointsChangeOptions } from '../change-types';

defineOptions({ name: 'TenantMemberPointsLog' });
const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('memberPointsLog', extraFilterFields.value),
);
const changeTypeOptions = computed(pointsChangeOptions);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'username', label: $t('system.texts.username') },
  {
    key: 'changeType',
    kind: 'select',
    label: $t('operations.member.changeType'),
    options: changeTypeOptions.value,
  },
  { key: 'reason', label: $t('operations.common.reason') },
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const loading = ref(false);
const dataSource = ref<MemberApi.PointsLogItem[]>([]);
const exportSelection = useTableExportSelection(() => dataSource.value.map((row) => row.id));
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const listTotal = useListTotal();
const searchForm = reactive({ memberId: undefined as string | undefined });

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'username',
    title: $t('member.pointsLog.memberAccount'),
    width: LIST_WIDTH.username,
  },
  {
    customRender: ({ text }: { text: string }) =>
      changeTypeOptions.value.find((option) => option.value === text)?.label ?? text,
    dataIndex: 'changeType',
    title: $t('member.pointsLog.type'),
    width: 160,
  },
  {
    dataIndex: 'points',
    align: 'right' as const,
    title: $t('member.pointsLog.changedPoints'),
    width: 120,
  },
  {
    dataIndex: 'balance',
    align: 'right' as const,
    title: $t('member.pointsLog.balance'),
    width: 120,
  },
  { dataIndex: 'reason', title: $t('member.pointsLog.reason'), width: 260 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('operations.member.changedAt'),
    width: LIST_WIDTH.dateTime,
  },
]);

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      memberId: applied.value.searchForm.memberId,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getMemberPointsLogApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('points_log', listParams, data);

    dataSource.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getMemberPointsLogApi({ ...listParams, exactTotal: true }, options),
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

onMounted(loadData);
const initialListSearch = { ...searchForm };
const {
  sorting,
  applied,
  refresh,
  search: handleListSearch,
} = useListQuery({
  clearSelection: exportSelection.clearSelection,
  filters: () => ({ searchForm, extraFilters }),
  load: loadData,
  pagination,
});
function handleListReset() {
  sorting.reset();
  resetListFilters(extraFilters);
  Object.assign(searchForm, initialListSearch);
  handleListSearch();
}
</script>

<template>
  <BusinessDataView
    :export-selection="exportSelection"
    :list-export="listExport"
    :title="$t('member.pointsLog.title')"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleListSearch">
        <a-form-item :label="$t('member.pointsLog.memberId')">
          <a-input
            v-model:value="searchForm.memberId"
            :placeholder="$t('member.pointsLog.memberId')"
          />
        </a-form-item>
        <a-form-item>
          <ListMoreFilters
            :model-value="extraFilters"
            :fields="completeFilterFields"
            @search="handleListSearch"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleListReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="memberPointsLog"
      :row-selection="exportSelection.rowSelection"
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showTotal: listTotal.text,
      }"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    />
  </BusinessDataView>
</template>
