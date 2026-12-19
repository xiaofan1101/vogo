<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { computed, ref, watch } from 'vue';

import { searchConfigItemsApi } from '#/api/config-center';
import { $t } from '#/locales';
import { LIST_WIDTH } from '#/utils/list-column-width';
defineOptions({ name: 'ConfigSearchDialog' });
const props = defineProps<{ appId?: string; keyword: string }>();
const searchOpen = defineModel<boolean>('open', { default: false });
const searchLoading = ref(false);
let searchSeq = 0;

const searchResults = ref<ConfigCenterApi.SearchItem[]>([]);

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

watch(searchOpen, async (value) => {
  if (!value) return;
  const seq = ++searchSeq;
  searchResults.value = [];
  searchLoading.value = true;
  try {
    const data = await searchConfigItemsApi({
      appId: props.appId,
      keyword: props.keyword,
      page: 1,
      pageSize: 100,
    });
    // 关掉后又换了关键字再搜时，丢弃上一次晚到的结果。
    if (seq === searchSeq) searchResults.value = data.items;
  } finally {
    if (seq === searchSeq) searchLoading.value = false;
  }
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
      :pagination="false"
      row-key="namespaceId"
      size="small"
    />
  </a-modal>
</template>
