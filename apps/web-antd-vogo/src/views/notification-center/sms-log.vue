<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { getSmsLogListApi, type SmsApi } from '#/api/notification-center/sms';
import ListMoreFilters from '#/components/list-more-filters.vue';
import { $t } from '#/locales';
import { completeListFilterFields } from '#/utils/complete-list-filter-fields';
import {
  buildListFilterParams,
  type ListFilterField,
  type ListFilterValues,
  resetListFilters,
} from '#/utils/list-filters';

defineOptions({ name: 'SmsLog' });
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
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const search = reactive({ phone: '', status: undefined as string | undefined, templateCode: '' });
const columns = computed(() => [
  { dataIndex: 'requestId', title: $t('operations.sms.requestId'), width: 200 },
  { dataIndex: 'templateCode', title: $t('operations.sms.templateCode'), width: 180 },
  { dataIndex: 'phoneMasked', title: $t('operations.sms.phone'), width: 150 },
  { dataIndex: 'templateSnapshot', title: $t('operations.sms.content'), width: 320 },
  { dataIndex: 'provider', title: $t('operations.sms.provider'), width: 120 },
  { dataIndex: 'error', title: $t('operations.common.error'), width: 260 },
  { dataIndex: 'sentAt', title: $t('operations.sms.sentAt'), width: 180 },
  { dataIndex: 'status', title: $t('operations.common.status'), width: 100 },
  { dataIndex: 'createdAt', title: $t('operations.sms.requestedAt'), width: 180 },
]);
async function loadData() {
  loading.value = true;
  try {
    const data = await getSmsLogListApi({
      ...buildListFilterParams(extraFilters),
      ...search,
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
  <div v-access:code="'sms:log:list'" class="p-4">
    <a-card :title="$t('operations.sms.logTitle')">
      <a-space class="mb-4" wrap>
        <a-input
          @press-enter="handleListSearch"
          v-model:value="search.templateCode"
          :placeholder="$t('operations.sms.templateCode')"
          allow-clear
        /><a-input
          @press-enter="handleListSearch"
          v-model:value="search.phone"
          :placeholder="$t('operations.sms.phone')"
          allow-clear
        /><a-select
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
            {{ item }}
          </a-select-option>
</a-select><ListMoreFilters
          v-model="extraFilters"
          :fields="completeFilterFields"
          @search="handleListSearch"
        /><a-button @click="handleListSearch"> {{ $t('operations.common.search') }} </a-button><a-button class="ml-2" @click="handleListReset">{{ $t('listFilter.reset') }}</a-button><a-button :loading="loading" @click="loadData">
          {{ $t('operations.common.refresh') }}
        </a-button>
</a-space><a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        scroll-x="1400"
        @change="
          (page: any) => {
            pagination.current = page.current || 1;
            loadData();
          }
        "
      />
    </a-card>
  </div>
</template>
