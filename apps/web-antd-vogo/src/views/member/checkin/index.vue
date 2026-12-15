<script lang="ts" setup>
import type { MemberApi } from '#/api/member/member';
import type { ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { getMemberCheckinListApi } from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import { useListTotal } from '#/composables/use-list-total';
import { $t } from '#/locales';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { buildListFilterParams, resetListFilters, setFilterDateRange } from '#/utils/list-filters';

defineOptions({ name: 'TenantMemberCheckin' });

const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('memberCheckin').filter(
    (field) => !field.key.startsWith('filter.createdAt.'),
  ),
);
const loading = ref(false);
const rows = ref<MemberApi.CheckinItem[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
  showTotal: (total: number) => listTotal.text(total),
});
const listTotal = useListTotal();
const search = reactive({ memberId: '' });
const dateRange = ref<[string, string]>();
const columns = computed(() => [
  { ellipsis: true, key: 'memberInfo', title: $t('member.list.memberInfo'), width: 260 },
  { dataIndex: 'checkinDate', title: $t('operations.member.checkinDate'), width: 140 },
  { dataIndex: 'rewardPoints', title: $t('operations.member.rewardPoints'), width: 120 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('operations.member.checkinAt'),
    width: 180,
  },
]);

async function loadData() {
  loading.value = true;
  try {
    const times: { createdFrom?: string; createdTo?: string } = {};
    setFilterDateRange(times, 'createdFrom', 'createdTo', dateRange.value);
    const listParams = {
      ...search,
      ...buildListFilterParams(extraFilters),
      ...times,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const data = await getMemberCheckinListApi(listParams);
    rows.value = data.items;
    pagination.total = data.total;
    listTotal.update(data, (options) =>
      getMemberCheckinListApi({ ...listParams, exactTotal: true }, options),
    );
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  pagination.current = 1;
  void loadData();
}

function handleReset() {
  search.memberId = '';
  dateRange.value = undefined;
  resetListFilters(extraFilters);
  handleSearch();
}

onMounted(loadData);
</script>

<template>
  <div v-access:code="'member:checkin:list'">
    <BusinessDataView :title="$t('operations.member.checkinTitle')">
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
            <a-button type="primary" html-type="submit">{{ $t('common.search') }}</a-button>
            <a-button class="ms-2" @click="handleReset">{{ $t('common.reset') }}</a-button>
          </a-form-item>
        </a-form>
      </template>
      <template #actions>
        <a-button :loading="loading" @click="loadData">{{ $t('common.refresh') }}</a-button>
      </template>
      <a-table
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
