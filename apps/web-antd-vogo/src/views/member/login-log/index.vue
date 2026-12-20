<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { MemberApi } from '#/api/member/member';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import { getMemberLoginLogApi } from '#/api/member/member';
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

defineOptions({ name: 'TenantMemberLoginLog' });
const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('memberLoginLog', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'ip', label: $t('listFilter.ip') },
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const loading = ref(false);
const dataSource = ref<MemberApi.LoginLogItem[]>([]);
const exportSelection = useTableExportSelection(() => dataSource.value.map((row) => row.id));
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const listTotal = useListTotal();
const searchForm = reactive({ keyword: '', success: undefined as string | undefined });

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'username',
    title: $t('member.common.account'),
    width: LIST_WIDTH.username,
  },
  { dataIndex: 'ip', title: 'IP', width: LIST_WIDTH.ip },
  { dataIndex: 'userAgent', title: 'User Agent', ellipsis: true, width: 320 },
  { dataIndex: 'success', title: $t('member.loginLog.result'), width: 100 },
  { dataIndex: 'message', title: $t('member.loginLog.message'), width: 180 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('member.loginLog.loginAt'),
    width: LIST_WIDTH.dateTime,
  },
]);

async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      keyword: applied.value.searchForm.keyword || undefined,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      success: applied.value.searchForm.success,
    };
    const data = await getMemberLoginLogApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('member_login_log', listParams, data);

    dataSource.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getMemberLoginLogApi({ ...listParams, exactTotal: true }, options),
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
const route = useRoute();
function applyAccount() {
  const value = route.query.account;
  if (typeof value === 'string' && value) {
    searchForm.keyword = value;
    handleListSearch();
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
    if (route.path === '/member/login-log') applyAccount();
  },
);
</script>

<template>
  <BusinessDataView
    :export-selection="exportSelection"
    :list-export="listExport"
    :title="$t('member.loginLog.title')"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleListSearch">
        <a-form-item :label="$t('member.common.account')">
          <a-input
            v-model:value="searchForm.keyword"
            allow-clear
            :placeholder="$t('member.loginLog.accountPlaceholder')"
          />
        </a-form-item>
        <a-form-item :label="$t('member.loginLog.result')">
          <a-select v-model:value="searchForm.success" allow-clear style="width: 120px">
            <a-select-option value="true">{{ $t('member.common.success') }}</a-select-option>
            <a-select-option value="false">{{ $t('member.common.failed') }}</a-select-option>
          </a-select>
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
      sort-resource="memberLoginLog"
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
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'success'">
          <a-tag :color="record.success ? 'green' : 'red'">
            {{ record.success ? $t('member.common.success') : $t('member.common.failed') }}
          </a-tag>
        </template>
      </template>
    </a-table>
  </BusinessDataView>
</template>
