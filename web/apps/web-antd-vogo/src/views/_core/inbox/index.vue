<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { NoticeApi } from '#/api/notification-center/notice';

import {
  computed,
  defineAsyncComponent,
  onActivated,
  onBeforeUnmount,
  onDeactivated,
  onMounted,
  reactive,
  ref,
  watch,
} from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  clearInboxApi,
  dismissInboxItemApi,
  getInboxApi,
  getInboxDetailApi,
  markAllInboxReadApi,
  markInboxReadApi,
  markInboxReadBatchApi,
  notifyInboxChanged,
} from '#/api/notification-center/notice';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { setFilterDateRange } from '#/utils/list-filters';
defineOptions({ name: 'Inbox' });
const t = (key: string) => $t(`notification-center.${key}`);
const route = useRoute();
const router = useRouter();
// 顶部铃铛用 ?id= 指定要打开的消息。页面会被缓存，切到别的页面后 useRoute 跟着变，只认自己这个地址上的 id。
const pagePath = route.path;
const addressedId = computed(() =>
  route.path === pagePath && typeof route.query.id === 'string' ? route.query.id : undefined,
);
const detail = ref<NoticeApi.InboxItem>();
const detailOpen = ref(false);
// 看流程时才加载。
const FlowDetail = defineAsyncComponent(
  () => import('#/views/flow-center/components/instance-detail.vue'),
);
const flowInstanceId = ref('');
const flowOpen = ref(false);
function viewFlow(id: string) {
  flowInstanceId.value = id;
  flowOpen.value = true;
}
const items = ref<NoticeApi.InboxItem[]>([]);
const loading = ref(false);
const {
  selectedIds: selected,
  handleBatchAction,
  runBatchAction,
  rowSelection,
  loadingAction,
  clearSelection,
} = useTableBatchSelection<NoticeApi.InboxItem>({
  onSuccess: refreshAfterChange,
});
const batchActions = computed(() => [
  {
    key: 'dismiss',
    label: $t('operations.common.batchDismiss'),
    danger: true,
    run: () => handleBatchAction(dismissInboxItemApi),
  },
]);
const unreadCount = ref(0);
const filter = reactive({
  keyword: '',
  sourceKind: undefined as string | undefined,
  unreadOnly: false,
});
const range = ref<[string, string]>();
const pagination = reactive({ current: 1, pageSize: 20, total: 0, showSizeChanger: true });
const columns = computed(() => [
  { title: t('subject'), dataIndex: 'title', key: 'title', width: 300 },
  { title: t('category'), dataIndex: 'sourceKind', key: 'sourceKind', width: 160 },
  { title: t('status'), dataIndex: 'isRead', key: 'status', width: 120 },
  {
    customRender: renderDateTimeCell,
    title: t('createdAt'),
    dataIndex: 'createdAt',
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(2),
]);
let requestSerial = 0;
async function loadData() {
  const serial = ++requestSerial;
  loading.value = true;
  try {
    // 服务端按 RFC 3339 解析时间，上限不含。
    const times: { createdFrom?: string; createdTo?: string } = {};
    setFilterDateRange(times, 'createdFrom', 'createdTo', applied.value.range);
    const data = await getInboxApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      ...applied.value.filter,
      ...times,
    });
    if (serial !== requestSerial) return;
    items.value = data.items;
    pagination.total = data.total;
    unreadCount.value = data.unreadCount;
  } finally {
    if (serial === requestSerial) loading.value = false;
  }
}
const { applied, refresh, search } = useListQuery({
  filters: () => ({ filter, range: range.value }),
  load: loadData,
  pagination,
  clearSelection,
});
function reset() {
  filter.keyword = '';
  filter.sourceKind = undefined;
  filter.unreadOnly = false;
  range.value = undefined;
  search();
}
let detailSerial = 0;
async function openDetail(id: string) {
  const serial = ++detailSerial;
  const result = await getInboxDetailApi(id);
  if (serial !== detailSerial) return;
  detail.value = result.item;
  detailOpen.value = true;
  if (!detail.value.isRead) {
    await markInboxReadApi(id);
    detail.value.isRead = true;
    await refreshAfterChange();
  }
}
/** 关闭详情并去掉地址里的 id：留着的话，再点同一条消息地址不变，详情打不开。 */
function closeDetail() {
  detailSerial++;
  detailOpen.value = false;
  if (addressedId.value === undefined) return;
  const query = { ...route.query };
  delete query.id;
  void router.replace({ query });
}
async function openAddressed() {
  const id = addressedId.value;
  if (id === undefined) {
    closeDetail();
    return;
  }
  try {
    await openDetail(id);
  } catch {
    // 请求层已提示。没能打开的去掉地址里的 id，再点一次可以重试。
    if (!detailOpen.value && addressedId.value === id) closeDetail();
  }
}
let isOwnChange = false;
/** 本页改过之后：通知顶部铃铛，本页自己刷新一次，不再响应这次通知。 */
async function refreshAfterChange() {
  isOwnChange = true;
  notifyInboxChanged();
  isOwnChange = false;
  await refresh();
}
/** 在顶部铃铛里清空、移除或标为已读之后，本页马上跟着刷新。 */
function handleInboxChanged() {
  if (!isOwnChange) void refresh().catch(() => {});
}
const marking = ref(false);
async function markSelected() {
  await runBatchAction('custom', async (ids) => {
    marking.value = true;
    try {
      await markInboxReadBatchApi(ids);
      message.success(t('markedRead'));
      await refreshAfterChange();
    } finally {
      marking.value = false;
    }
  });
}
async function markAll() {
  await markAllInboxReadApi();
  await refreshAfterChange();
}
async function remove(item: NoticeApi.InboxItem) {
  await dismissInboxItemApi([item.id]);
  await refreshAfterChange();
}
function clearAll() {
  Modal.confirm({
    title: $t('core.inbox.clearTitle'),
    content: $t('core.inbox.clearConfirm'),
    async onOk() {
      await clearInboxApi();
      await refreshAfterChange();
    },
  });
}
const reload = () => {
  void loadData().catch(() => {});
};
let refreshTimer: number | undefined;
let wasDeactivated = false;
function startRefresh() {
  // 页面被缓存、没有显示时不刷新，回来时会重新读取；重复登记同一个函数只算一次。
  window.addEventListener('vogo:inbox-changed', handleInboxChanged);
  if (refreshTimer === undefined)
    refreshTimer = window.setInterval(() => {
      if (!loading.value && selected.value.length === 0 && !detailOpen.value) reload();
    }, 30_000);
}
function stopRefresh() {
  window.removeEventListener('vogo:inbox-changed', handleInboxChanged);
  if (refreshTimer !== undefined) window.clearInterval(refreshTimer);
  refreshTimer = undefined;
}
watch(addressedId, openAddressed);
onMounted(() => {
  reload();
  startRefresh();
  if (addressedId.value !== undefined) void openAddressed();
});
onActivated(() => {
  if (wasDeactivated) reload();
  wasDeactivated = false;
  startRefresh();
});
onDeactivated(() => {
  wasDeactivated = true;
  stopRefresh();
});
onBeforeUnmount(() => {
  requestSerial++;
  stopRefresh();
});
</script>
<template>
  <BusinessDataView
    :title="t('inboxTitle')"
    :description="$t('core.inbox.unreadCount', { count: unreadCount })"
  >
    <!-- 未读数放在标题下的说明里：一直显示（含 0 条），标题区高度不随未读数变化。 -->
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="t('keyword')">
          <a-input v-model:value="filter.keyword" allow-clear :placeholder="t('searchInbox')" />
        </a-form-item>
        <a-form-item :label="t('category')">
          <a-select
            v-model:value="filter.sourceKind"
            allow-clear
            :placeholder="t('category')"
            :style="{ width: '150px' }"
            :options="
              ['announcement', 'system', 'task'].map((value) => ({ value, label: t(value) }))
            "
          />
        </a-form-item>
        <a-form-item :label="t('createdAt')">
          <HistoryRangePicker v-model:value="range" />
        </a-form-item>
        <a-form-item>
          <a-checkbox v-model:checked="filter.unreadOnly" @change="search">
            {{ t('unreadOnly') }}
          </a-checkbox>
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <a-button :disabled="unreadCount === 0" @click="markAll">{{ t('markAll') }}</a-button>
      <a-button :disabled="pagination.total === 0" @click="clearAll">
        {{ $t('core.inbox.clear') }}
      </a-button>
    </template>
    <template #batch>
      <TableBatchActions
        :selected-count="selected.length"
        :busy="loading"
        :loading-action="loadingAction"
        @clear="clearSelection"
        :actions="batchActions"
        v-slot="{ disabled }"
      >
        <a-button :loading="marking" :disabled="disabled" @click="markSelected">{{
          t('markSelected')
        }}</a-button>
      </TableBatchActions>
    </template>
    <a-table
      size="middle"
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="pagination"
      :scroll="{ x: 930 }"
      row-key="id"
      :row-selection="rowSelection"
      @change="
        (page: TablePaginationConfig) => {
          pagination.current = page.current ?? 1;
          pagination.pageSize = page.pageSize ?? pagination.pageSize;
          loadData();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'title'">
          <a-button type="link" class="max-w-full !px-0 !text-start" @click="openDetail(record.id)">
            <span
              class="block min-w-0 truncate"
              :class="{ 'font-semibold': !record.isRead }"
              :title="record.title"
            >
              {{ record.title }}
            </span>
          </a-button>
        </template>
        <template v-else-if="column.key === 'sourceKind'">
          {{ t(record.sourceKind || 'announcement') }}
        </template>
        <template v-else-if="column.key === 'status'">
          <a-tag :color="record.isRead ? 'default' : 'blue'">
            {{ t(record.isRead ? 'read' : 'unread') }}
          </a-tag>
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            { key: 'openDetail', label: t('detail'), run: () => openDetail(record.id) },
            {
              key: 'remove',
              label: $t('core.inbox.remove'),
              danger: true,
              run: () => remove(record),
            },
          ]"
        />
      </template>
    </a-table>
    <a-drawer
      :open="detailOpen"
      :width="600"
      :title="detail?.title"
      @close="closeDetail"
      @after-open-change="
        (value: boolean) => {
          if (!value) detail = undefined;
        }
      "
    >
      <template v-if="detail">
        <div class="mb-5 flex flex-wrap items-center gap-3 text-sm text-muted-foreground">
          <a-tag>{{ t(detail.sourceKind || 'announcement') }}</a-tag>
          <span>{{ formatDateTime(detail.createdAt) }}</span>
        </div>
        <p class="whitespace-pre-wrap break-words text-sm leading-7">
          {{ detail.content }}
        </p>
        <a-button
          v-if="detail.flowInstanceId"
          class="mt-5"
          type="primary"
          @click="viewFlow(detail.flowInstanceId)"
        >
          {{ t('viewFlow') }}
        </a-button>
      </template>
    </a-drawer>
    <FlowDetail v-if="flowInstanceId" v-model:open="flowOpen" :id="flowInstanceId" />
  </BusinessDataView>
</template>
