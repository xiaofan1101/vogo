<script setup lang="ts">
import type { ConfigCenterApi } from '#/api/config-center';

import { computed, ref } from 'vue';

import { searchConfigItemsApi } from '#/api/config-center';
import { $t } from '#/locales';
import { LIST_WIDTH } from '#/utils/list-column-width';
defineOptions({ name: 'ConfigSearchDialog' });
const searchOpen = ref(false);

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

async function handleSearch(keyword: string, appId?: string) {
  if (!keyword.trim()) return;
  const data = await searchConfigItemsApi({
    appId,
    keyword,
    page: 1,
    pageSize: 100,
  });
  searchResults.value = data.items;
  searchOpen.value = true;
}

defineExpose({ open: handleSearch });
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
      :pagination="false"
      row-key="namespaceId"
      size="small"
    />
  </a-modal>
</template>
