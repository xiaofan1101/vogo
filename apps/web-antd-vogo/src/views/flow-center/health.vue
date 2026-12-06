<script setup lang="ts">
import type { FlowIssue } from '#/api/flow-center';

import { onMounted, reactive, ref } from 'vue';

import { getFlowHealthApi } from '#/api/flow-center';
import BusinessDataView from '#/components/business-data-view.vue';
import { $t } from '#/locales';

import { t } from './helpers';
defineOptions({ name: 'FlowHealth' });
const view = ref('definitions');
const keyword = ref('');
const loading = ref(false);
const items = ref<FlowIssue[]>([]);
const page = reactive({ current: 1, pageSize: 20, total: 0 });
async function load() {
  loading.value = true;
  try {
    const d = await getFlowHealthApi({
      view: view.value,
      keyword: keyword.value,
      page: page.current,
      pageSize: page.pageSize,
    });
    items.value = d.items;
    page.total = d.total;
  } finally {
    loading.value = false;
  }
}
function search() {
  page.current = 1;
  void load();
}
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
          <a-button type="primary" html-type="submit">{{ $t('common.search') }}</a-button>
          <a-button class="ml-2" @click="reset">{{ $t('common.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <template #actions>
      <a-button :loading="loading" @click="load">{{ $t('common.refresh') }}</a-button>
    </template>
    <a-tabs v-model:active-key="view" @change="search">
      <a-tab-pane key="definitions" :tab="t('definitionIssues')" />
      <a-tab-pane key="runtime" :tab="t('runtimeIssues')" />
    </a-tabs>
    <a-alert class="mb-4" type="info" show-icon :message="t('healthHint')" />
    <a-spin :spinning="loading">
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
    <div class="mt-5 flex items-center justify-between">
      <span class="text-muted-foreground">{{ t('checkedObjects') }} {{ page.total }}</span>
      <a-pagination
        v-model:current="page.current"
        :page-size="page.pageSize"
        :total="page.total"
        @change="load"
      />
    </div>
  </BusinessDataView>
</template>
