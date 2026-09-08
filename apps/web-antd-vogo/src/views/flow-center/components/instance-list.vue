<script setup lang="ts">
import type { FlowInstance } from '#/api/flow-center';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { getFlowInstancesApi } from '#/api/flow-center';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListPageToolbar from '#/components/list-page-toolbar.vue';

import { statusColor, t, timeText } from '../helpers';
import Delegation from './delegation.vue';
import Detail from './instance-detail.vue';
defineOptions({ name: 'FlowInstanceList' });
const props = defineProps<{ tasks?: boolean }>();
const { hasAccessByCodes } = useAccess();
const view = ref(props.tasks ? 'todo' : 'related');
const loading = ref(false);
const items = ref<FlowInstance[]>([]);
const filters = reactive({
  keyword: '',
  status: undefined as string | undefined,
  priority: undefined as string | undefined,
  definitionId: undefined as string | undefined,
  initiatorId: undefined as string | undefined,
  deptId: undefined as string | undefined,
  overdue: false,
});
const range = ref<[string, string]>();
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showSizeChanger: true });
const detailOpen = ref(false);
const selected = ref('');
const delegationOpen = ref(false);
const tabs = computed(() =>
  props.tasks
    ? ['todo', 'done', 'cc', 'mine']
    : hasAccessByCodes(['flow:instance:manage'])
      ? ['related', 'manage']
      : ['related'],
);
async function load() {
  loading.value = true;
  try {
    const d = await getFlowInstancesApi({
      view: view.value,
      ...filters,
      createdFrom: range.value?.[0],
      createdTo: range.value?.[1],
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
  Object.assign(filters, {
    keyword: '',
    status: undefined,
    priority: undefined,
    definitionId: undefined,
    initiatorId: undefined,
    deptId: undefined,
    overdue: false,
  });
  range.value = undefined;
  search();
}
function show(row: FlowInstance) {
  selected.value = row.id;
  detailOpen.value = true;
}
onMounted(load);
const columns = computed(() => [
  { title: t('title'), key: 'title', dataIndex: 'title', width: 280, ellipsis: true },
  { title: t('flowVersion'), key: 'flowVersion', width: 200, ellipsis: true },
  {
    title: t('initiator'),
    key: 'initiator',
    dataIndex: 'initiatorName',
    width: 140,
    ellipsis: true,
  },
  { title: t('priority'), key: 'priority', width: 100, ellipsis: true },
  { title: t('endedAt'), key: 'endedAt', width: 180, ellipsis: true },
  { title: t('status'), key: 'status', width: 150, ellipsis: true },
  { title: t('createdAt'), key: 'createdAt', width: 180, ellipsis: true },
  { title: t('actions'), key: 'action', fixed: 'right' as const, width: 90, ellipsis: true },
]);
</script>
<template>
  <section class="m-4 rounded-lg border bg-card">
    <header class="flex items-center justify-between border-b px-5 py-4">
      <h1 class="m-0 text-lg font-semibold">{{ t(tasks ? 'todoTitle' : 'instances') }}</h1>
    </header>
    <div class="px-5">
      <a-tabs v-model:active-key="view" @change="search">
        <a-tab-pane v-for="item in tabs" :key="item" :tab="t(item)" />
      </a-tabs>
    </div>
    <div class="px-5 pb-5">
      <ListPageToolbar class="py-4">
        <template #search>
          <a-form layout="inline" @submit.prevent="search">
            <a-form-item :label="t('keyword')">
              <a-input
                v-model:value="filters.keyword"
                :placeholder="t('searchInstances')"
                allow-clear
              />
</a-form-item><a-form-item :label="t('status')">
              <a-select
                v-model:value="filters.status"
                :placeholder="t('status')"
                allow-clear
                style="width: 130px"
                :options="
                  ['running', 'returned', 'blocked', 'approved', 'rejected', 'cancelled'].map(
                    (value) => ({ value, label: t(value) }),
                  )
                "
              />
</a-form-item><a-form-item :label="t('priority')">
              <a-select
                v-model:value="filters.priority"
                :placeholder="t('priority')"
                allow-clear
                style="width: 130px"
                :options="
                  ['normal', 'urgent', 'critical'].map((value) => ({ value, label: t(value) }))
                "
              />
            </a-form-item>
            <a-form-item>
              <a-popover trigger="click" placement="bottomLeft">
                <template #content>
                  <div class="grid w-[420px] max-w-[calc(100vw-64px)] gap-3">
                    <a-input
                      v-model:value="filters.definitionId"
                      :placeholder="t('definitionId')"
                    /><a-input
                      v-model:value="filters.initiatorId"
                      :placeholder="t('initiatorId')"
                    /><a-input v-model:value="filters.deptId" :placeholder="t('deptId')" /><label>{{
                      t('createdAt')
                    }}</label><HistoryRangePicker v-model:value="range" /><a-checkbox
                      v-model:checked="filters.overdue"
                    >
                      {{ t('overdueOnly') }}
</a-checkbox><a-button type="primary" @click="search">{{ t('search') }}</a-button>
                  </div>
</template><a-button>{{ t('moreFilters') }}</a-button>
              </a-popover>
</a-form-item><a-form-item>
              <a-space>
                <a-button type="primary" html-type="submit">{{ t('search') }}</a-button><a-button @click="reset">{{ t('reset') }}</a-button>
              </a-space>
            </a-form-item>
          </a-form>
</template><template #actions>
          <a-button
            v-if="tasks && hasAccessByCodes(['flow:task:handle'])"
            @click="delegationOpen = true"
          >
            {{ t('delegation') }}
          </a-button>
          <a-button :loading="loading" @click="load">{{ t('refresh') }}</a-button>
        </template>
      </ListPageToolbar>
      <a-table
        size="middle"
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        :scroll="{ x: 1320 }"
        @change="
          (p: any) => {
            pagination.current = p.current;
            pagination.pageSize = p.pageSize;
            load();
          }
        "
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'title'">
            <a-button type="link" class="!p-0" @click="show(record)">{{ record.title }}</a-button>
            <div class="text-xs text-muted-foreground">{{ record.number }}</div>
          </template>
          <template v-else-if="column.key === 'flowVersion'">
            {{ record.flowName }} · v{{ record.version }}
          </template>
          <template v-else-if="column.key === 'status'">
            <a-tag :color="statusColor(record.status)">{{ t(record.status) }}</a-tag><a-tag v-if="record.overdue" color="red">{{ t('overdue') }}</a-tag>
          </template>
          <template v-else-if="column.key === 'priority'">{{ t(record.priority) }}</template>
          <template v-else-if="column.key === 'createdAt' || column.key === 'endedAt'">
            {{ timeText(record[column.key]) }}
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button type="link" @click="show(record)">{{ t('detail') }}</a-button>
          </template>
        </template>
      </a-table>
    </div>
    <Detail v-model:open="detailOpen" :id="selected" @changed="load" /><Delegation
      v-model:open="delegationOpen"
    />
  </section>
</template>
