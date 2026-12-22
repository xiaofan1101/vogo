<script lang="ts" setup>
import type { TablePaginationConfig } from 'ant-design-vue';

import type { SmsApi } from '#/api/notification-center/sms';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { getSmsLogListApi } from '#/api/notification-center/sms';
import BusinessDataView from '#/components/business-data-view.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { smsProviderLabel } from '#/utils/code-labels';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';

defineOptions({ name: 'SmsLog' });
const { listExport, setListExport } = useListExport();
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('smsLog', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'requestId', label: $t('operations.sms.requestId') },
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);

const loading = ref(false);
const rows = ref<SmsApi.LogItem[]>([]);
const exportSelection = useTableExportSelection(() => rows.value.map((row) => row.id));
const listTotal = useListTotal();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
  showTotal: listTotal.text,
});
const search = reactive({ phone: '', status: undefined as string | undefined, templateCode: '' });
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'requestId',
    title: $t('operations.sms.requestId'),
    width: 200,
  },
  { dataIndex: 'templateCode', title: $t('operations.sms.templateCode'), width: 180 },
  { dataIndex: 'phoneMasked', title: $t('operations.sms.phone'), width: 150 },
  { dataIndex: 'templateSnapshot', title: $t('operations.sms.content'), width: 320 },
  {
    customRender: ({ text }: { text: string }) => smsProviderLabel(text),
    dataIndex: 'provider',
    title: $t('operations.sms.provider'),
    width: 180,
  },
  { dataIndex: 'error', title: $t('operations.common.error'), width: 260 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'sentAt',
    title: $t('operations.sms.sentAt'),
    width: LIST_WIDTH.dateTime,
  },
  {
    customRender: ({ text }: { text: string }) => $t(`operations.sms.statuses.${text}`),
    dataIndex: 'status',
    title: $t('operations.common.status'),
    width: LIST_WIDTH.status,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('operations.sms.requestedAt'),
    width: LIST_WIDTH.dateTime,
  },
]);
async function loadData() {
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const listParams = {
      ...buildListFilterParams(applied.value.extraFilters),
      ...applied.value.search,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getSmsLogListApi(listParams);
    if (!sortRequest.accept()) return;
    setListExport('sms_log', listParams, data);

    rows.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getSmsLogListApi({ ...listParams, exactTotal: true }, options),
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
</script>

<template>
  <div class="h-full" v-access:code="'sms:log:list'">
    <BusinessDataView
      :export-selection="exportSelection"
      :list-export="listExport"
      :title="$t('operations.sms.logTitle')"
    >
      <template #search>
        <a-form layout="inline" @submit.prevent="handleListSearch">
          <a-form-item :label="$t('operations.sms.templateCode')">
            <a-input
              v-model:value="search.templateCode"
              :placeholder="$t('operations.sms.templateCode')"
              allow-clear
            />
          </a-form-item>
          <a-form-item :label="$t('operations.sms.phone')">
            <a-input
              v-model:value="search.phone"
              :placeholder="$t('operations.sms.phone')"
              allow-clear
            />
          </a-form-item>
          <a-form-item :label="$t('operations.common.status')">
            <a-select
              v-model:value="search.status"
              :placeholder="$t('operations.common.status')"
              allow-clear
              style="width: 140px"
            >
              <a-select-option
                v-for="item in ['sending', 'sent', 'failed', 'unknown']"
                :key="item"
                :value="item"
              >
                {{ $t(`operations.sms.statuses.${item}`) }}
              </a-select-option>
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
        sort-resource="smsLog"
        :row-selection="exportSelection.rowSelection"
        size="middle"
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        scroll-x="1400"
        @change="
          (page: TablePaginationConfig) => {
            pagination.current = page.current ?? 1;
            pagination.pageSize = page.pageSize ?? pagination.pageSize;
            loadData();
          }
        "
      />
    </BusinessDataView>
  </div>
</template>
