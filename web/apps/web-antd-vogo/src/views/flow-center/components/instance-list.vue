<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { FlowInstance } from '#/api/flow-center';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';

import { getFlowInstancesApi } from '#/api/flow-center';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useListTotal } from '#/composables/use-list-total';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { getInclusiveFilterRange } from '#/utils/list-filters';

import { peopleText, statusColor, t, timeText } from '../helpers';
import { useFlowChanged } from '../use-flow-changed';
import ActorSelect from './actor-select.vue';
import Delegation from './delegation.vue';
import Detail from './instance-detail.vue';
defineOptions({ name: 'FlowInstanceList' });
const props = defineProps<{ tasks?: boolean }>();
const { hasAccessByCodes } = useAccess();
const view = ref(props.tasks ? 'todo' : 'related');
const loading = ref(false);
const items = ref<FlowInstance[]>([]);
const exportSelection = useTableExportSelection(() => items.value.map((row) => row.id));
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
const listTotal = useListTotal();
const pagination = reactive({
  current: 1,
  pageSize: 20,
  total: 0,
  showSizeChanger: true,
  showTotal: listTotal.text,
});
const detailOpen = ref(false);
const selected = ref('');
const delegationOpen = ref(false);
const tabs = computed(() => {
  if (props.tasks) return ['todo', 'done', 'cc', 'mine'];
  return hasAccessByCodes(['flow:instance:manage']) ? ['related', 'manage'] : ['related'];
});
// 能选人的权限和后端选人接口一致；部门条件只用来在管理视角里缩小范围。
const canFilterInitiator = computed(() =>
  hasAccessByCodes(['flow:task:handle', 'flow:instance:manage', 'flow:definition:list']),
);
const canFilterDept = computed(
  () => view.value === 'manage' && hasAccessByCodes(['flow:instance:manage']),
);
async function load() {
  // 快速切换标签或翻页时响应可能乱序：只认最后发出的请求，先发后到的旧结果不能盖掉当前标签的列表。
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    // 服务端上限含（<=），按带时区的 UTC 时间发送，补到所选最后一秒的末尾。
    const [createdFrom, createdTo] = getInclusiveFilterRange(applied.value.range) || [];
    const listParams = {
      view: view.value,
      ...applied.value.filters,
      createdFrom,
      createdTo,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const d = await getFlowInstancesApi({ ...listParams, ...listTotal.position(listParams) });
    if (!isCurrent()) return;
    // 办完当前页最后几条后这一页已经空了，退回最后一页，不能显示成「暂无数据」。
    // 总数还没数准时（totalCapped）不知道最后一页在哪，往前退一页。
    const last = d.totalCapped ? pagination.current - 1 : Math.ceil(d.total / pagination.pageSize);
    if (d.items.length === 0 && last > 0 && pagination.current > last) {
      pagination.current = last;
      await load();
      return;
    }
    items.value = d.items;
    listTotal.update(pagination, listParams, d, getFlowInstancesApi);
  } finally {
    if (isCurrent()) loading.value = false;
  }
}
const { applied, beginRequest, refresh, search } = useListQuery({
  clearSelection: exportSelection.clearSelection,
  filters: () => ({ filters, range: range.value }),
  load,
  pagination,
});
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
function switchView() {
  // 其他标签页没有部门条件，留着会看不出列表为什么变少。
  if (!canFilterDept.value) filters.deptId = undefined;
  search();
}
function show(row: FlowInstance) {
  selected.value = row.id;
  detailOpen.value = true;
}
onMounted(load);
useFlowChanged(load);
const columns = computed(() => [
  {
    fixed: 'left' as const,
    title: t('title'),
    key: 'title',
    dataIndex: 'title',
    width: 280,
    ellipsis: true,
  },
  { title: t('currentStep'), dataIndex: 'currentStep', width: 180 },
  { title: t('currentHandlers'), key: 'currentHandlers', width: 240, ellipsis: true },
  ...(view.value === 'todo'
    ? [{ title: t('dueAt'), key: 'dueAt', width: LIST_WIDTH.dateTime, ellipsis: true }]
    : []),
  { title: t('priority'), key: 'priority', width: 100, ellipsis: true },
  {
    title: t('initiator'),
    key: 'initiator',
    dataIndex: 'initiatorName',
    width: LIST_WIDTH.personName,
    ellipsis: true,
  },
  { dataIndex: 'flowName', title: $t('flow-center.name'), width: LIST_WIDTH.name },
  { title: $t('listColumns.overdue'), dataIndex: 'overdue', width: 135 },
  { title: t('endedAt'), key: 'endedAt', width: LIST_WIDTH.dateTime, ellipsis: true },
  { dataIndex: 'number', title: $t('listColumns.instanceNumber'), width: 240 },
  { dataIndex: 'version', title: $t('listColumns.version'), width: 110 },
  { title: t('status'), key: 'status', width: 130 },
  { title: t('createdAt'), key: 'createdAt', width: LIST_WIDTH.dateTime, ellipsis: true },
  createActionColumn(1),
]);
</script>
<template>
  <BusinessDataView
    :export-selection="exportSelection"
    :title="t(tasks ? 'todoTitle' : 'instances')"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="t('keyword')">
          <a-input
            v-model:value="filters.keyword"
            :placeholder="t('searchInstances')"
            allow-clear
          />
        </a-form-item>
        <a-form-item :label="t('status')">
          <a-select
            v-model:value="filters.status"
            :placeholder="t('status')"
            allow-clear
            style="width: 130px"
            :options="
              [
                'running',
                'returned',
                'blocked',
                'approved',
                'rejected',
                'withdrawn',
                'cancelled',
              ].map((value) => ({ value, label: t(value) }))
            "
          />
        </a-form-item>
        <a-form-item :label="t('priority')">
          <a-select
            v-model:value="filters.priority"
            :placeholder="t('priority')"
            allow-clear
            style="width: 130px"
            :options="['normal', 'urgent', 'critical'].map((value) => ({ value, label: t(value) }))"
          />
        </a-form-item>
        <a-form-item>
          <a-popover trigger="click" placement="bottomLeft">
            <template #content>
              <div class="grid w-[420px] max-w-[calc(100vw-64px)] gap-3">
                <label>{{ t('flow') }}</label>
                <ActorSelect v-model:value="filters.definitionId" kind="definitions" />
                <template v-if="canFilterInitiator">
                  <label>{{ t('initiator') }}</label>
                  <ActorSelect v-model:value="filters.initiatorId" />
                </template>
                <template v-if="canFilterDept">
                  <label>{{ t('dept') }}</label>
                  <ActorSelect v-model:value="filters.deptId" kind="depts" />
                </template>
                <label>{{ t('createdAt') }}</label>
                <HistoryRangePicker v-model:value="range" />
                <a-checkbox v-model:checked="filters.overdue">
                  {{ t('overdueOnly') }}
                </a-checkbox>
                <a-button type="primary" @click="search">{{ $t('common.search') }}</a-button>
              </div>
            </template>
            <a-button>{{ t('moreFilters') }}</a-button>
          </a-popover>
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <a-button
        v-if="tasks && hasAccessByCodes(['flow:task:handle'])"
        @click="delegationOpen = true"
      >
        {{ t('delegation') }}
      </a-button>
    </template>
    <a-tabs v-model:active-key="view" @change="switchView">
      <a-tab-pane v-for="item in tabs" :key="item" :tab="t(item)" />
    </a-tabs>
    <a-table
      :row-selection="exportSelection.rowSelection"
      size="middle"
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="pagination"
      row-key="id"
      :scroll="{ x: 1320 }"
      @change="
        (p: TablePaginationConfig) => {
          pagination.current = p.current ?? 1;
          pagination.pageSize = p.pageSize ?? pagination.pageSize;
          load();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'title'">
          <a-button type="link" class="max-w-full !p-0" @click="show(record)">
            <span class="block min-w-0 truncate" :title="record.title">{{ record.title }}</span>
          </a-button>
        </template>
        <template v-else-if="column.dataIndex === 'version'">v{{ record.version }}</template>
        <template v-else-if="column.key === 'status'">
          <a-tag :color="statusColor(record.status)">{{ t(record.status) }}</a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'overdue'">
          <a-tag v-if="record.overdue" color="red">{{ t('overdue') }}</a-tag>
          <template v-else>—</template>
        </template>
        <template v-else-if="column.key === 'currentHandlers'">
          {{ peopleText(record.currentHandlers, record.currentHandlerTotal) }}
        </template>
        <template v-else-if="column.key === 'priority'">{{ t(record.priority) }}</template>
        <template v-else-if="['createdAt', 'dueAt', 'endedAt'].includes(column.key)">
          {{ timeText(record[column.key]) }}
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[{ key: 'show', label: t('detail'), run: () => show(record) }]"
        />
      </template>
    </a-table>
    <Detail v-model:open="detailOpen" :id="selected" /><Delegation v-model:open="delegationOpen" />
  </BusinessDataView>
</template>
