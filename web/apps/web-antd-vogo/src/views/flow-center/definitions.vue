<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { FlowDefinition } from '#/api/flow-center';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { getFlowDefinitionsApi } from '#/api/flow-center';
import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';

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
  const sortRequest = sorting.start();
  try {
    const d = await getFlowDefinitionsApi({
      ...applied.value,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    if (!sortRequest.accept()) return;
    items.value = d.items;
    pagination.total = d.total;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}
const { sorting, applied, refresh, search } = useListQuery({
  filters: () => filters,
  load,
  pagination,
});
function reset() {
  sorting.reset();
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
  {
    fixed: 'left' as const,
    title: t('name'),
    key: 'name',
    dataIndex: 'name',
    width: 240,
    ellipsis: true,
  },
  { dataIndex: 'code', title: $t('flow-center.code'), width: 190 },
  { title: t('category'), key: 'category', dataIndex: 'category', width: 140, ellipsis: true },
  {
    title: t('description'),
    key: 'description',
    dataIndex: 'description',
    width: 280,
    ellipsis: true,
  },
  { title: t('revision'), key: 'revision', dataIndex: 'revision', width: 110, ellipsis: true },
  { title: $t('listColumns.publication'), dataIndex: 'publishedVersionId', width: 280 },
  { title: t('status'), key: 'status', width: LIST_WIDTH.status },
  { title: t('updatedAt'), key: 'updatedAt', width: LIST_WIDTH.dateTime, ellipsis: true },
  createActionColumn(1),
]);
</script>
<template>
  <BusinessDataView :title="t('definitions')">
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="t('keyword')">
          <a-input
            v-model:value="filters.keyword"
            :placeholder="t('searchDefinitions')"
            allow-clear
          />
        </a-form-item>
        <a-form-item :label="t('category')">
          <a-input v-model:value="filters.category" :placeholder="t('category')" allow-clear />
        </a-form-item>
        <a-form-item :label="t('status')">
          <a-select
            v-model:value="filters.status"
            :placeholder="t('status')"
            allow-clear
            style="width: 120px"
            :options="['enabled', 'disabled'].map((value) => ({ value, label: t(value) }))"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <ListCreateButton v-if="hasAccessByCodes(['flow:definition:manage'])" @click="edit()">
        {{ t('newDefinition') }}
      </ListCreateButton>
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="flowDefinition"
      size="middle"
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="pagination"
      row-key="id"
      :scroll="{ x: 1190 }"
      @change="
        (p: TablePaginationConfig) => {
          pagination.current = p.current ?? 1;
          pagination.pageSize = p.pageSize ?? pagination.pageSize;
          load();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'status'">
          <a-tag :color="record.enabled ? 'green' : 'default'">
            {{ t(record.enabled ? 'enabled' : 'disabled') }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'publishedVersionId'">
          <a-tag v-if="record.publishedVersionId === '0'">{{ t('unpublished') }}</a-tag>
          <div v-else class="flex min-w-0 items-center gap-2">
            <span class="min-w-0 truncate" :title="t('published')">{{ t('published') }}</span>
            <a-tag v-if="record.unpublishedChanges" class="!me-0 shrink-0" color="orange">
              {{ t('unpublishedChanges') }}
            </a-tag>
          </div>
        </template>
        <template v-else-if="column.key === 'updatedAt'">
          {{ timeText(record.updatedAt) }}
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[{ key: 'edit', label: t('design'), run: () => edit(record.id) }]"
        />
      </template>
    </a-table>
    <Designer v-model:open="open" :id="selected" @saved="load" />
  </BusinessDataView>
</template>
