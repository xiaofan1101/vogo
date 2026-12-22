<script setup lang="ts">
import type { FlowIssue } from '#/api/flow-center';

import { onMounted, reactive, ref } from 'vue';

import { getFlowHealthApi } from '#/api/flow-center';
import BusinessDataView from '#/components/business-data-view.vue';
import ListPagination from '#/components/list-pagination.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { formatListCount } from '#/composables/use-list-total';

import { t } from './helpers';
defineOptions({ name: 'FlowHealth' });
const view = ref('definitions');
const keyword = ref('');
const loading = ref(false);
const items = ref<FlowIssue[]>([]);
const page = reactive({ current: 1, pageSize: 10, total: 0 });

// 流程体检按受检对象分页，每个对象可能对应零个或多个问题。
function checkedObjects(total: number) {
  return `${t('checkedObjects')} ${formatListCount(total)}`;
}

async function load() {
  loading.value = true;
  try {
    const d = await getFlowHealthApi({
      view: view.value,
      keyword: applied.value.keyword,
      page: page.current,
      pageSize: page.pageSize,
    });
    items.value = d.items;
    page.total = d.total;
  } finally {
    loading.value = false;
  }
}
const { applied, refresh, search } = useListQuery({
  filters: () => ({ keyword: keyword.value }),
  load,
  pagination: page,
});
function reset() {
  keyword.value = '';
  search();
}
onMounted(load);
</script>
<template>
  <BusinessDataView :title="t('health')">
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="t('keyword')">
          <a-input v-model:value="keyword" :placeholder="t('searchName')" allow-clear />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-tabs v-model:active-key="view" @change="search">
      <a-tab-pane key="definitions" :tab="t('definitionIssues')" />
      <a-tab-pane key="runtime" :tab="t('runtimeIssues')" />
    </a-tabs>
    <a-alert class="mb-4" type="info" show-icon :message="t('healthHint')" />
    <a-spin wrapper-class-name="list-page-items" :spinning="loading">
      <a-empty v-if="!items.length" :description="t('noIssues')" />
      <a-list v-else :data-source="items">
        <template #renderItem="{ item }">
          <a-list-item>
            <a-list-item-meta :title="item.name" :description="item.message" />
            <a-tag color="orange">
              {{ t(item.kind) }}
            </a-tag>
          </a-list-item>
        </template>
      </a-list>
    </a-spin>
    <ListPagination
      class="mt-5"
      :loading="loading"
      :show-total="checkedObjects"
      v-model:current="page.current"
      v-model:page-size="page.pageSize"
      :total="page.total"
      @change="load"
    />
  </BusinessDataView>
</template>
