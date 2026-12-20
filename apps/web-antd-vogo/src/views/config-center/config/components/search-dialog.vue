<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { ConfigCenterApi } from '#/api/config-center';

import { computed, reactive, ref, watch } from 'vue';

import { searchConfigItemsApi } from '#/api/config-center';
import { $t } from '#/locales';
import { LIST_WIDTH } from '#/utils/list-column-width';
defineOptions({ name: 'ConfigSearchDialog' });
const props = defineProps<{ appId?: string; keyword: string }>();
const searchOpen = defineModel<boolean>('open', { default: false });
const searchLoading = ref(false);
let searchSeq = 0;

const searchResults = ref<ConfigCenterApi.SearchItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });

const searchColumns = computed(() => [
  { dataIndex: 'appName', title: $t('config-center.common.application'), width: 180 },
  {
    dataIndex: 'environment',
    title: $t('config-center.common.environment'),
    width: LIST_WIDTH.environment,
  },
  { dataIndex: 'namespace', title: $t('config-center.common.namespace'), width: 150 },
  { dataIndex: 'key', title: $t('config-center.config.configKey'), width: 210 },
  { dataIndex: 'value', title: $t('config-center.common.value'), ellipsis: true, width: 320 },
]);

async function load({ current = 1, pageSize = pagination.pageSize }: TablePaginationConfig = {}) {
  const seq = ++searchSeq;
  searchLoading.value = true;
  try {
    const data = await searchConfigItemsApi({
      appId: props.appId,
      keyword: props.keyword,
      page: current,
      pageSize,
    });
    // 关掉后又换了关键字再搜时，丢弃上一次晚到的结果。
    if (seq !== searchSeq) return;
    searchResults.value = data.items;
    Object.assign(pagination, { current, pageSize, total: data.total });
  } finally {
    if (seq === searchSeq) searchLoading.value = false;
  }
}

watch(searchOpen, (value) => {
  if (!value) return;
  searchResults.value = [];
  pagination.current = 1;
  pagination.total = 0;
  void load();
});
</script>
<template>
  <a-modal
    v-model:open="searchOpen"
    :footer="null"
    :title="$t('config-center.config.configSearch')"
    width="900px"
  >
    <a-table
      :scroll="{ x: 'max-content' }"
      :columns="searchColumns"
      data-field-resource="config-center:item"
      :data-source="searchResults"
      :loading="searchLoading"
      :pagination="pagination"
      :row-key="(item: ConfigCenterApi.SearchItem) => `${item.namespaceId}:${item.key}`"
      size="small"
      @change="load"
    />
  </a-modal>
</template>
