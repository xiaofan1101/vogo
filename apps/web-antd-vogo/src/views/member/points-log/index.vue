<script lang="ts" setup>
import type { MemberApi } from '#/api/member/member';
import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { getMemberPointsLogApi } from '#/api/member/member';
import BusinessDataView from '#/components/business-data-view.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import { $t } from '#/locales';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { buildListFilterParams, resetListFilters } from '#/utils/list-filters';
import { listTotalText } from '#/utils/list-total';

defineOptions({ name: 'TenantMemberPointsLog' });
const extraFilters = reactive<ListFilterValues>({});
const completeFilterFields = computed(() =>
  completeListFilterFields('memberPointsLog', extraFilterFields.value),
);
const extraFilterFields = computed<ListFilterField[]>(() => [
  { key: 'username', label: $t('system.texts.username') },
  { key: 'changeType', label: $t('operations.member.changeType') },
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
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
/** 总数超过后端上限（10000 条）时只显示「10000+」并提示缩小范围。 */
const totalCapped = ref(false);
const searchForm = reactive({ memberId: undefined as string | undefined });

const columns = computed(() => [
  { dataIndex: 'username', title: $t('member.pointsLog.memberAccount'), width: 160 },
  { dataIndex: 'changeType', title: $t('member.pointsLog.type'), width: 120 },
  { dataIndex: 'points', title: $t('member.pointsLog.changedPoints'), width: 120 },
  { dataIndex: 'balance', title: $t('member.pointsLog.balance'), width: 120 },
  { dataIndex: 'reason', title: $t('member.pointsLog.reason'), width: 260 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('operations.member.changedAt'),
    width: 180,
  },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getMemberPointsLogApi({
      ...buildListFilterParams(extraFilters),
      memberId: searchForm.memberId,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
    totalCapped.value = data.totalCapped ?? false;
  } finally {
    loading.value = false;
  }
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

onMounted(loadData);
const initialListSearch = { ...searchForm };
function handleListSearch() {
  pagination.current = 1;
  void loadData();
}
function handleListReset() {
  resetListFilters(extraFilters);
  Object.assign(searchForm, initialListSearch);
  handleListSearch();
}
</script>

<template>
  <BusinessDataView :title="$t('member.pointsLog.title')">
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
          <a-button type="primary" html-type="submit">{{ $t('common.search') }}</a-button>
          <a-button class="ms-2" @click="handleListReset">{{ $t('common.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <a-table
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
        showTotal: (total: number) => listTotalText(total, totalCapped),
      }"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    />
  </BusinessDataView>
</template>
