<script setup lang="ts">
import type { FlowIssue } from '#/api/flow-center';

import { onMounted, reactive, ref } from 'vue';

import { getFlowHealthApi } from '#/api/flow-center';
import ListPageToolbar from '#/components/list-page-toolbar.vue';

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
onMounted(load);
</script>
<template>
  <section class="m-4 rounded-lg border bg-card">
    <header class="border-b px-5 py-4">
      <h1 class="m-0 text-lg font-semibold">{{ t('health') }}</h1>
    </header>
    <div class="px-5 pb-5">
      <a-tabs v-model:active-key="view" @change="search">
        <a-tab-pane key="definitions" :tab="t('definitionIssues')" /><a-tab-pane
          key="runtime"
          :tab="t('runtimeIssues')"
        />
</a-tabs><ListPageToolbar class="py-4">
        <template #search>
          <a-form layout="inline" @submit.prevent="search">
            <a-form-item :label="t('keyword')">
              <a-input v-model:value="keyword" :placeholder="t('searchName')" allow-clear />
            </a-form-item>
            <a-form-item>
              <a-space>
                <a-button type="primary" html-type="submit">{{ t('search') }}</a-button>
                <a-button
                  @click="
                    keyword = '';
                    search();
                  "
                  >
{{ t('reset') }}
</a-button>
              </a-space>
            </a-form-item>
          </a-form>
</template><template #actions>
          <a-button :loading="loading" @click="load">{{ t('refresh') }}</a-button>
        </template>
</ListPageToolbar><a-alert class="mb-5" type="info" show-icon :message="t('healthHint')" /><a-spin
        :spinning="loading"
      >
        <a-empty v-if="!items.length" :description="t('noIssues')" /><a-list
          v-else
          :data-source="items"
        >
          <template #renderItem="{ item }">
            <a-list-item>
              <a-list-item-meta :title="item.name" :description="item.message" /><a-tag
                color="orange"
              >
                {{ t(item.kind) }}
              </a-tag>
            </a-list-item>
          </template>
        </a-list>
      </a-spin>
      <div class="mt-5 flex items-center justify-between">
        <span class="text-muted-foreground">{{ t('checkedObjects') }} {{ page.total }}</span><a-pagination
          v-model:current="page.current"
          :page-size="page.pageSize"
          :total="page.total"
          @change="load"
        />
      </div>
    </div>
  </section>
</template>
