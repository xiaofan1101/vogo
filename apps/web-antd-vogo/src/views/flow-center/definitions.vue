<script setup lang="ts">
import type { FlowDefinition } from '#/api/flow-center';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { getFlowDefinitionsApi } from '#/api/flow-center';
import ListPageToolbar from '#/components/list-page-toolbar.vue';

import Designer from './components/designer.vue';
import { t, timeText } from './helpers';
defineOptions({ name: 'FlowDefinitions' });
const { hasAccessByCodes } = useAccess();
const items = ref<FlowDefinition[]>([]);
const loading = ref(false);
const open = ref(false);
const selected = ref('0');
const filters = reactive({ keyword: '', category: '', status: undefined as string | undefined });
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showSizeChanger: true });
async function load() {
  loading.value = true;
  try {
    const d = await getFlowDefinitionsApi({
      ...filters,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    items.value = d.items;
    pagination.total = d.total;
  } finally {
    loading.value = false;
  }
}
function search() {
  pagination.current = 1;
  void load();
}
function reset() {
  filters.keyword = '';
  filters.category = '';
  filters.status = undefined;
  search();
}
function edit(id = '0') {
  selected.value = id;
  open.value = true;
}
onMounted(load);
const columns = computed(() => [
  { title: t('name'), key: 'name', dataIndex: 'name', width: 240, ellipsis: true },
  { title: t('category'), key: 'category', dataIndex: 'category', width: 140, ellipsis: true },
  {
    title: t('description'),
    key: 'description',
    dataIndex: 'description',
    width: 280,
    ellipsis: true,
  },
  { title: t('revision'), key: 'revision', dataIndex: 'revision', width: 90, ellipsis: true },
  { title: t('status'), key: 'status', width: 160, ellipsis: true },
  { title: t('updatedAt'), key: 'updatedAt', width: 180, ellipsis: true },
  { title: t('actions'), key: 'action', fixed: 'right' as const, width: 100, ellipsis: true },
]);
</script>
<template>
  <section class="m-4 rounded-lg border bg-card">
    <header class="border-b px-5 py-4">
      <h1 class="m-0 text-lg font-semibold">{{ t('definitions') }}</h1>
    </header>
    <div class="px-5 pb-5">
      <ListPageToolbar class="py-4">
        <template #search>
          <a-form layout="inline" @submit.prevent="search">
            <a-form-item :label="t('keyword')">
              <a-input
                v-model:value="filters.keyword"
                :placeholder="t('searchDefinitions')"
                allow-clear
              />
</a-form-item><a-form-item :label="t('category')">
              <a-input
                v-model:value="filters.category"
                :placeholder="t('category')"
                allow-clear
              />
</a-form-item><a-form-item :label="t('status')">
              <a-select
                v-model:value="filters.status"
                :placeholder="t('status')"
                allow-clear
                style="width: 120px"
                :options="['enabled', 'disabled'].map((value) => ({ value, label: t(value) }))"
              />
</a-form-item><a-form-item>
              <a-space>
                <a-button type="primary" html-type="submit">{{ t('search') }}</a-button><a-button @click="reset">{{ t('reset') }}</a-button>
              </a-space>
            </a-form-item>
          </a-form>
</template><template #actions>
          <a-button @click="load">{{ t('refresh') }}</a-button><a-button
            v-if="hasAccessByCodes(['flow:definition:manage'])"
            type="primary"
            @click="edit()"
          >
            + {{ t('newDefinition') }}
          </a-button>
        </template>
      </ListPageToolbar>
      <a-table
        size="middle"
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        :scroll="{ x: 1190 }"
        @change="
          (p: any) => {
            pagination.current = p.current;
            pagination.pageSize = p.pageSize;
            load();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">
            <strong>{{ record.name }}</strong>
            <div class="text-xs text-muted-foreground">{{ record.code }}</div>
          </template>
          <template v-else-if="column.key === 'status'">
            <a-tag :color="record.enabled ? 'green' : 'default'">
              {{ t(record.enabled ? 'enabled' : 'disabled') }}
</a-tag><a-tag v-if="record.publishedVersionId === '0'">
              {{ t('unpublished') }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'updatedAt'">
            {{ timeText(record.updatedAt) }}
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button type="link" @click="edit(record.id)">{{ t('design') }}</a-button>
          </template>
        </template>
      </a-table>
    </div>
    <Designer v-model:open="open" :id="selected" @saved="load" />
  </section>
</template>
