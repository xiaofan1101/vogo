<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { MemberApi } from '#/api/member/member';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { getMemberBalanceLogApi } from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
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
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';

import { balanceChangeOptions } from '../change-types';

defineOptions({ name: 'TenantMemberBalanceLog' });
const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('memberBalanceLog', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'username', label: $t('system.texts.username') },
  { key: 'bizNo', label: $t('operations.member.bizNo') },
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const loading = ref(false);
const rows = ref<MemberApi.BalanceLogItem[]>([]);
const exportSelection = useTableExportSelection(() => rows.value.map((row) => row.id));
const listTotal = useListTotal();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
  showTotal: listTotal.text,
});
const search = reactive({ changeType: undefined as string | undefined, memberId: '' });
const changeTypeOptions = computed(balanceChangeOptions);
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'username',
    title: $t('operations.member.username'),
    width: LIST_WIDTH.account,
  },
  { dataIndex: 'memberId', title: $t('operations.member.memberId'), width: LIST_WIDTH.id },
  {
    customRender: ({ text }: { text: string }) =>
      changeTypeOptions.value.find((option) => option.value === text)?.label ?? text,
    dataIndex: 'changeType',
    title: $t('operations.member.changeType'),
    width: 160,
  },
  {
    dataIndex: 'amount',
    align: 'right' as const,
    title: $t('operations.member.amount'),
    width: 120,
  },
  {
    align: 'right' as const,
    dataIndex: 'beforeBalance',
    title: $t('operations.member.beforeBalance'),
    width: 140,
  },
  {
    align: 'right' as const,
    dataIndex: 'afterBalance',
    title: $t('operations.member.afterBalance'),
    width: 130,
  },
  { dataIndex: 'bizNo', title: $t('operations.member.bizNo'), width: 260 },
  { dataIndex: 'reason', title: $t('operations.common.reason'), width: 240 },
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
      changeType: applied.value.search.changeType,
      memberId: applied.value.search.memberId || undefined,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getMemberBalanceLogApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('balance_log', listParams, data);

    rows.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getMemberBalanceLogApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

onMounted(loadData);
const initialListSearch = { ...search };
const {
  sorting,
  applied,
  refresh,
  search: handleListSearch,
} = useListQuery({
  clearSelection: exportSelection.clearSelection,
  filters: () => ({ search, extraFilters }),
  load: loadData,
  pagination,
});
function handleListReset() {
  sorting.reset();
  resetListFilters(extraFilters);
  Object.assign(search, initialListSearch);
  handleListSearch();
}

useFieldAccess('member:balance-log');
</script>

<template>
  <div class="h-full" v-access:code="'member:balance:list'">
    <BusinessDataView
      :export-selection="exportSelection"
      :list-export="listExport"
      :title="$t('operations.member.balanceLogTitle')"
    >
      <template #search>
        <a-form layout="inline" @submit.prevent="handleListSearch">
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
          <a-form-item :label="$t('operations.member.changeType')">
            <a-select
              v-model:value="search.changeType"
              :options="changeTypeOptions"
              :placeholder="$t('listFilter.all')"
              allow-clear
              style="width: 160px"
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
        sort-resource="memberBalanceLog"
        :row-selection="exportSelection.rowSelection"
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        scroll-x="1200"
        @change="
          (page: TablePaginationConfig) => {
            pagination.current = page.current ?? 1;
            pagination.pageSize = page.pageSize ?? pagination.pageSize;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record, text }">
          <template v-if="column.dataIndex === 'username'">{{ record.username || '—' }}</template>
          <template
            v-else-if="
              ['amount', 'beforeBalance', 'afterBalance'].includes(String(column.dataIndex))
            "
          >
            {{ Number(text).toLocaleString() }}
          </template>
        </template>
      </a-table>
    </BusinessDataView>
  </div>
</template>
