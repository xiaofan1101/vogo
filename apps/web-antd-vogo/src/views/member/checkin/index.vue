<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { getMemberCheckinListApi, type MemberApi } from '#/api/member/member';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import { $t } from '#/locales';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import {
  buildListFilterParams,
  type ListFilterValues,
  resetListFilters,
} from '#/utils/list-filters';
import { setFilterDateRange } from '#/utils/list-filters';

defineOptions({ name: 'TenantMemberCheckin' });

const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('memberCheckin').filter(
    (field) => !field.key.startsWith('filter.createdAt.'),
  ),
);
const loading = ref(false);
const rows = ref<MemberApi.CheckinItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const search = reactive({ memberId: '' });
const dateRange = ref<[string, string]>();
const columns = computed(() => [
  { key: 'memberInfo', title: $t('member.list.memberInfo'), width: 260 },
  { dataIndex: 'checkinDate', title: $t('operations.member.checkinDate'), width: 140 },
  { dataIndex: 'rewardPoints', title: $t('operations.member.rewardPoints'), width: 120 },
  { dataIndex: 'createdAt', title: $t('operations.member.checkinAt'), width: 180 },
]);

async function loadData() {
  loading.value = true;
  try {
    const times: { createdFrom?: string; createdTo?: string } = {};
    setFilterDateRange(times, 'createdFrom', 'createdTo', dateRange.value);
    const data = await getMemberCheckinListApi({
      ...search,
      ...buildListFilterParams(extraFilters),
      ...times,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    rows.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

onMounted(loadData);
</script>

<template>
  <div v-access:code="'member:checkin:list'" class="p-4">
    <a-card :title="$t('operations.member.checkinTitle')">
      <a-space class="mb-4" wrap>
        <a-input
          v-model:value="search.memberId"
          :placeholder="$t('operations.member.memberId')"
          allow-clear
        />
        <HistoryRangePicker
          v-model:value="dateRange"
          :aria-label="$t('operations.member.checkinAt')"
        />
        <ListMoreFilters
          v-model="extraFilters"
          :fields="completeFilterFields"
          @search="
            pagination.current = 1;
            loadData();
          "
        />
        <a-button
          @click="
            search.memberId = '';
            dateRange = undefined;
            resetListFilters(extraFilters);
            pagination.current = 1;
            loadData();
          "
        >
          {{ $t('common.reset') }}
        </a-button>
        <a-button
          @click="
            pagination.current = 1;
            loadData();
          "
        >
          {{ $t('operations.common.search') }}
        </a-button>
        <a-button :loading="loading" @click="loadData">
          {{ $t('operations.common.refresh') }}
        </a-button>
      </a-space>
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
            <div>{{ record.username || '—' }}</div>
            <div class="font-mono text-xs text-gray-500">{{ record.memberId }}</div>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
