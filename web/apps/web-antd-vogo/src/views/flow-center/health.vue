<script setup lang="ts">
import type { FlowIssue } from '#/api/flow-center';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { getFlowHealthApi } from '#/api/flow-center';
import BusinessDataView from '#/components/business-data-view.vue';
import ListPagination from '#/components/list-pagination.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import { useListQuery } from '#/composables/use-list-query';

import Detail from './components/instance-detail.vue';
import { t } from './helpers';
import { useFlowChanged } from './use-flow-changed';
defineOptions({ name: 'FlowHealth' });
const view = ref('definitions');
const keyword = ref('');
const loading = ref(false);
const items = ref<FlowIssue[]>([]);
const page = reactive({ current: 1, pageSize: 10, total: 0 });

// 运行问题要在流程详情里改派、重试或终止，有实例管理权限的可以直接打开。
const { hasAccessByCodes } = useAccess();
const canManage = computed(() => hasAccessByCodes(['flow:instance:manage']));
const detailOpen = ref(false);
const selected = ref('');
function show(issue: FlowIssue) {
  selected.value = issue.id;
  detailOpen.value = true;
}

async function load() {
  // 快速切换标签时响应可能乱序：只认最后发出的请求，「定义问题」的结果不能显示在「运行问题」下面。
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const d = await getFlowHealthApi({
      view: view.value,
      keyword: applied.value.keyword,
      page: page.current,
      pageSize: page.pageSize,
    });
    if (!isCurrent()) return;
    items.value = d.items;
    page.total = d.total;
    // 只列有问题的：处理掉几条后当前页可能已经空了，退回最后一页，不能显示成「未发现问题」。
    const last = Math.ceil(d.total / page.pageSize);
    if (d.items.length === 0 && last > 0 && page.current > last) {
      page.current = last;
      await load();
    }
  } finally {
    if (isCurrent()) loading.value = false;
  }
}
const { applied, beginRequest, refresh, search } = useListQuery({
  filters: () => ({ keyword: keyword.value }),
  load,
  pagination: page,
});
function reset() {
  keyword.value = '';
  search();
}
onMounted(load);
useFlowChanged(load);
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
              {{ t(item.kind === 'runtime' ? 'runtimeIssues' : item.kind) }}
            </a-tag>
            <template v-if="item.kind === 'runtime' && canManage" #actions>
              <a-button type="link" @click="show(item)">{{ t('detail') }}</a-button>
            </template>
          </a-list-item>
        </template>
      </a-list>
    </a-spin>
    <ListPagination
      class="mt-5"
      :loading="loading"
      v-model:current="page.current"
      v-model:page-size="page.pageSize"
      :total="page.total"
      @change="load"
    />
    <Detail v-model:open="detailOpen" :id="selected" />
  </BusinessDataView>
</template>
