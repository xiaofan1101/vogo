<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { getMemberBalanceLogApi, type MemberApi } from '#/api/member/member';
import ListMoreFilters from '#/components/list-more-filters.vue';
import { $t } from '#/locales';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import {
  buildListFilterParams,
  type ListFilterField,
  type ListFilterValues,
  resetListFilters,
} from '#/utils/list-filters';

defineOptions({ name: 'TenantMemberBalanceLog' });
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
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const search = reactive({ changeType: '', memberId: '' });
const columns = computed(() => [
  { key: 'memberInfo', title: $t('member.list.memberInfo'), width: 260 },
  { dataIndex: 'changeType', title: $t('operations.member.changeType'), width: 120 },
  { dataIndex: 'amount', title: $t('operations.member.amount'), width: 120 },
  { dataIndex: 'beforeBalance', title: $t('operations.member.beforeBalance'), width: 130 },
  { dataIndex: 'afterBalance', title: $t('operations.member.afterBalance'), width: 130 },
  { dataIndex: 'bizNo', title: $t('operations.member.bizNo'), width: 190 },
  { dataIndex: 'reason', title: $t('operations.common.reason'), width: 240 },
  { dataIndex: 'createdAt', title: $t('operations.member.changedAt'), width: 180 },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getMemberBalanceLogApi({
      ...buildListFilterParams(extraFilters),
      changeType: search.changeType || undefined,
      memberId: search.memberId || undefined,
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
const initialListSearch = { ...search };
function handleListSearch() {
  pagination.current = 1;
  void loadData();
}
function handleListReset() {
  resetListFilters(extraFilters);
  Object.assign(search, initialListSearch);
  handleListSearch();
}
</script>

<template>
  <div v-access:code="'member:balance:list'" class="p-4">
    <a-card :title="$t('operations.member.balanceLogTitle')">
      <a-space class="mb-4" wrap>
        <a-input
          @press-enter="handleListSearch"
          v-model:value="search.memberId"
          :placeholder="$t('operations.member.memberId')"
          allow-clear
        />
        <a-input
          @press-enter="handleListSearch"
          v-model:value="search.changeType"
          :placeholder="$t('operations.member.changeType')"
          allow-clear
        />
        <ListMoreFilters
          v-model="extraFilters"
          :fields="completeFilterFields"
          @search="handleListSearch"
        /><a-button @click="handleListSearch"> {{ $t('operations.common.search') }} </a-button><a-button class="ml-2" @click="handleListReset">{{ $t('listFilter.reset') }}</a-button>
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
        scroll-x="1200"
        @change="
          (page: any) => {
            pagination.current = page.current || 1;
            loadData();
          }
        "
      >
        <template #bodyCell="{ column, record, text }">
          <template v-if="column.key === 'memberInfo'">
            <div>{{ record.username || '—' }}</div>
            <div class="font-mono text-xs text-gray-500">{{ record.memberId }}</div>
          </template>
          <template
            v-else-if="
              ['amount', 'beforeBalance', 'afterBalance'].includes(String(column.dataIndex))
            "
          >
            {{ Number(text).toLocaleString() }}
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>
