<script setup lang="ts">
import type { DeletedDataApi } from '#/api/system/deleted-data';
import type { ListExport } from '#/composables/use-list-export';
import type { TableExportSelection } from '#/composables/use-table-batch-selection';

import {
  computed,
  nextTick,
  onBeforeUnmount,
  onDeactivated,
  reactive,
  ref,
  useSlots,
  watch,
} from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';
import { formatDateTime } from '@vben/utils';

import { useResizeObserver } from '@vueuse/core';
import { message, Modal } from 'ant-design-vue';

import {
  getDeletedDataListApi,
  previewDeletedDataApi,
  purgeDeletedDataApi,
  restoreDeletedDataApi,
} from '#/api/system/deleted-data';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';

import DeletedDataPanel from './deleted-data-panel.vue';
import { deletedFieldWidth, deletedResourceFields } from './deleted-data-resources';
import ListPageToolbar from './list-page-toolbar.vue';
import ListSearchActions from './list-search-actions.vue';
import { provideTableExport } from './resizable-table/table-export';
import TableExportButton from './resizable-table/table-export-button.vue';
import TableBatchActions from './table-batch-actions.vue';

defineOptions({ name: 'BusinessDataView' });

const props = defineProps<{
  description?: string;
  /** 当前表格最近一次成功加载的查询快照。 */
  listExport?: ListExport;
  /** 仅供导出勾选，业务写操作使用 batch 插槽。 */
  exportSelection?: TableExportSelection;
  fields?: { key: string; title: string }[];
  /** 卡片撑满内容区高度：内容不够高时也延伸到底部，切换内容时底边不跟着上下跳。 */
  fill?: boolean;
  /** 不传时只作为页面外框，没有回收站入口。 */
  resource?: string;
  resources?: string[];
  targetTenantId?: string;
  title?: string;
}>();
const emit = defineEmits<{ openDeleted: []; restored: [] }>();
const slots = useSlots();

const page = ref<HTMLElement>();
const viewport = computed(() => page.value?.parentElement);
const scrollList = ref(false);

// 扣除标题、筛选、统计卡片和分页的实际高度。空间不够时只滚动整页，避免两条纵向滚动条。
// 这里只按外框或可用区域的尺寸变化重新计算，行数不会参与高度分配。
const MIN_LIST_HEIGHT = 240;
useResizeObserver([page, viewport], () => {
  const root = page.value;
  const host = viewport.value;
  if (!root || !host?.clientHeight) return;
  const content = root.querySelector<HTMLElement>(
    '.business-data-view__body > .list-page-items, .app-table--main .ant-table-content',
  );
  if (!content) {
    scrollList.value = false;
    return;
  }
  const remaining = host.clientHeight - (root.offsetHeight - content.offsetHeight);
  scrollList.value = remaining >= MIN_LIST_HEIGHT;
});

// 插槽可能随页面状态出现或消失（如 <template v-if #search>），每次渲染时现查，不能缓存。
function hasToolbar() {
  return Boolean(
    slots.search || slots.batch || slots.actions || props.listExport || props.exportSelection,
  );
}

// 分页列表登记到这里，导出放在表格工具栏末尾；没有工具栏的页面放在标题行右侧。
const tableExport = provideTableExport();
const pageTitle = computed(
  () => props.title ?? (props.resource ? $t(`deleted-data.resources.${props.resource}`) : ''),
);
const { hasAccessByCodes } = useAccess();
const availableResources = computed(() =>
  (props.resources ?? (props.resource ? [props.resource] : [])).filter((key) =>
    hasAccessByCodes([`${key}:deleted:list`]),
  ),
);
const selectedResource = ref(props.resource ?? '');
const resource = computed(() =>
  availableResources.value.includes(selectedResource.value)
    ? selectedResource.value
    : (availableResources.value[0] ?? props.resource ?? ''),
);
const resourceFields = computed(() =>
  props.fields && resource.value === props.resource
    ? props.fields
    : deletedResourceFields(resource.value),
);
const canView = computed(() => availableResources.value.length > 0);
const canRestore = computed(
  () => canView.value && hasAccessByCodes([`${resource.value}:deleted:restore`]),
);
const canPurge = computed(
  () => canView.value && hasAccessByCodes([`${resource.value}:deleted:purge`]),
);
// 首次查询一并取得平台的打开方式。一次查看期间保持容器不变，退出动画结束后再卸载。
const viewMode = ref<DeletedDataApi.ViewMode>();
const deleted = ref(false);
const inline = computed(() => deleted.value && viewMode.value === 'inline');
const keyword = ref('');
const loading = ref(false);
const opening = computed(() => loading.value && !viewMode.value);
const busy = ref(false);
const rows = ref<DeletedDataApi.Item[]>([]);
const {
  clearSelection,
  selectedIds: selected,
  selectedRows,
  rowSelection: batchSelection,
} = useTableBatchSelection<DeletedDataApi.Item>();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
let requestVersion = 0;

const columns = computed(() => [
  ...resourceFields.value.map((field) => ({
    dataIndex: ['values', field.key],
    key: field.key,
    title: field.title,
    width: deletedFieldWidth(field.key),
    ellipsis: true,
  })),
  {
    key: 'deletedBy',
    dataIndex: 'deletedBy',
    title: $t('deleted-data.deletedBy'),
    width: LIST_WIDTH.actor,
  },
  { key: 'deletedAt', title: $t('deleted-data.deletedAt'), width: LIST_WIDTH.dateTime },
  createActionColumn(2, 220),
]);

const rowSelection = computed(() =>
  canRestore.value || canPurge.value ? batchSelection.value : undefined,
);
const selectedPurgeBlocked = computed(() =>
  selectedRows.value.some((row) => row.purgeBlockedReason),
);
function reasonText(reason: string | undefined) {
  return reason ? $t(`deleted-data.${reason}`) : '';
}
const selectedRestoreBlocked = computed(() =>
  selectedRows.value.some((row) => row.restoreBlockedReason),
);
// 窄屏可能滚动整页，宽屏则在表格或卡片列表内滚动。只在原位切换时暂存位置。
let restoreScroll: (() => void) | undefined;
function rememberScroll() {
  const root = page.value;
  if (!root) return;
  const host = root.closest<HTMLElement>('[data-layout-region="scroll"]') ?? viewport.value;
  const elements = [
    ...root.querySelectorAll<HTMLElement>('.app-table--main .ant-table-content, .list-page-items'),
  ];
  if (host) elements.push(host);
  const positions = elements.map((element) => ({
    element,
    top: element.scrollTop,
    left: element.scrollLeft,
  }));
  const wasScrolling = scrollList.value;
  restoreScroll = () => {
    scrollList.value = wasScrolling;
    void nextTick(() => {
      for (const { element, top, left } of positions) {
        element.scrollTop = top;
        element.scrollLeft = left;
      }
    });
  };
  if (host) host.scrollTop = 0;
}

function clearDeletedRows() {
  requestVersion++;
  rows.value = [];
  clearSelection();
  pagination.current = 1;
  pagination.total = 0;
  loading.value = false;
}

function finishClose() {
  deleted.value = false;
  viewMode.value = undefined;
  clearDeletedRows();
  restoreScroll?.();
  restoreScroll = undefined;
}

function closeDeleted() {
  if (busy.value || !deleted.value) return;
  if (viewMode.value === 'inline') {
    finishClose();
    return;
  }
  requestVersion++;
  deleted.value = false;
}

function openDeleted() {
  if (busy.value || loading.value || viewMode.value) return;
  void loadData(true);
}

onBeforeUnmount(() => {
  requestVersion++;
});
onDeactivated(() => {
  if (opening.value) clearDeletedRows();
  else closeDeleted();
});

async function loadData(openingView = false) {
  if ((!openingView && !deleted.value) || !canView.value) return;
  const version = ++requestVersion;
  loading.value = true;
  try {
    const result = await getDeletedDataListApi({
      resource: resource.value,
      targetTenantId: props.targetTenantId,
      keyword: applied.value,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    if (version !== requestVersion || !canView.value) return;
    if (openingView) {
      if (result.viewMode === 'inline') rememberScroll();
      viewMode.value = result.viewMode;
      deleted.value = true;
      props.exportSelection?.clearSelection();
      emit('openDeleted');
    }
    rows.value = result.items;
    pagination.total = result.total;
  } finally {
    if (version === requestVersion) loading.value = false;
  }
}

const { applied, search, refresh } = useListQuery({
  clearSelection,
  filters: () => keyword.value,
  load: loadData,
  pagination,
});

function reset() {
  keyword.value = '';
  return search();
}

function changePage(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = Math.min(page.pageSize, 100);
  void loadData();
}

function restoreNotice() {
  if (resource.value.startsWith('agent-manager:')) return $t('deleted-data.restoreAgentNotice');
  if (resource.value === 'job-center:job') return $t('deleted-data.restoreJobNotice');
  if (resource.value === 'config-center:item') return $t('deleted-data.restoreDraftNotice');
  if (
    [
      'config-center:app',
      'config-center:cluster',
      'config-center:environment',
      'config-center:link',
      'config-center:namespace',
      'job-center:alert',
      'monitor:alert-rule',
      'system:cron',
      'tenant:package',
    ].includes(resource.value)
  ) {
    return $t('deleted-data.restoreDisabledNotice');
  }
  return '';
}

function impactMessageKey(action: DeletedDataApi.Action, deferred: boolean | undefined) {
  if (deferred) return 'deleted-data.deferredPurgeImpact';
  return action === 'purge' ? 'deleted-data.purgeImpact' : 'deleted-data.restoreImpact';
}

async function mutate(action: DeletedDataApi.Action, ids: string[]) {
  if (
    busy.value ||
    ids.length === 0 ||
    (action === 'restore' ? !canRestore.value : !canPurge.value) ||
    [...rows.value, ...selectedRows.value].some(
      (row) =>
        ids.includes(row.id) &&
        (action === 'restore' ? row.restoreBlockedReason : row.purgeBlockedReason),
    )
  )
    return;
  busy.value = true;
  try {
    const data = { resource: resource.value, targetTenantId: props.targetTenantId, ids };
    const impact = await previewDeletedDataApi({ ...data, action });
    if (
      !deleted.value ||
      data.resource !== resource.value ||
      data.targetTenantId !== props.targetTenantId ||
      !canView.value ||
      (action === 'restore' ? !canRestore.value : !canPurge.value)
    ) {
      busy.value = false;
      return;
    }
    Modal.confirm({
      title: $t(action === 'purge' ? 'deleted-data.purgeConfirm' : 'deleted-data.restoreConfirm'),
      content:
        $t(impactMessageKey(action, impact.deferred), {
          records: impact.records,
          related: impact.relatedCount,
        }) + (action === 'restore' ? ` ${restoreNotice()}` : ''),
      okText: $t(action === 'purge' ? 'deleted-data.purge' : 'deleted-data.restore'),
      okButtonProps: { danger: action === 'purge' },
      onCancel() {
        busy.value = false;
      },
      async onOk() {
        if (
          !deleted.value ||
          data.resource !== resource.value ||
          data.targetTenantId !== props.targetTenantId ||
          !canView.value ||
          (action === 'restore' ? !canRestore.value : !canPurge.value)
        ) {
          busy.value = false;
          return;
        }
        busy.value = true;
        try {
          await (action === 'restore' ? restoreDeletedDataApi(data) : purgeDeletedDataApi(data));
          clearSelection();
          message.success($t('deleted-data.success'));
          if (action === 'restore') emit('restored');
          await loadData();
          if (rows.value.length === 0 && pagination.current > 1) {
            pagination.current--;
            await loadData();
          }
        } finally {
          busy.value = false;
        }
      },
    });
  } catch (error) {
    busy.value = false;
    throw error;
  }
}

watch([canView, resource, () => props.targetTenantId], () => {
  // 资源或目标租户变化时丢弃旧结果。权限撤销时立即移除可见内容，不等抽屉动画。
  if (!canView.value || !deleted.value) {
    finishClose();
    return;
  }
  clearDeletedRows();
  void loadData();
});
</script>

<template>
  <div
    ref="page"
    class="business-data-view p-4"
    :class="{ 'business-data-view--fill': props.fill, 'business-data-view--scroll': scrollList }"
    :style="{ '--list-min-height': `${MIN_LIST_HEIGHT}px` }"
  >
    <section class="business-data-view__card rounded-lg border bg-card">
      <header class="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
        <!-- 标题行最低按按钮高度（32px）：右侧有没有按钮，标题区都一样高，下面的筛选栏和表格位置不变。 -->
        <div class="flex min-h-8 min-w-0 items-center gap-3">
          <div>
            <h1 class="m-0 flex flex-wrap items-center gap-2 text-lg font-semibold">
              <span>{{ pageTitle }}</span>
              <slot v-if="!inline" name="titleExtra"></slot>
              <span
                v-if="inline"
                class="inline-flex h-6 shrink-0 items-center rounded-md bg-primary/10 px-2 text-xs font-medium leading-none text-primary"
              >
                {{ $t('deleted-data.open') }}
              </span>
            </h1>
            <p v-if="description" class="mb-0 mt-1 text-sm text-muted-foreground">
              {{ description }}
            </p>
          </div>
        </div>
        <a-button
          v-if="inline"
          class="business-data-view__navigation"
          :aria-label="$t('deleted-data.back')"
          :disabled="busy"
          @click="closeDeleted"
        >
          <template #icon><IconifyIcon icon="lucide:arrow-left" class="rtl:rotate-180" /></template>
          {{ $t('deleted-data.back') }}
        </a-button>
        <div
          v-else-if="slots.extra || canView || (tableExport.available.value && !hasToolbar())"
          class="flex flex-wrap items-center justify-end gap-2"
        >
          <TableExportButton
            v-if="tableExport.available.value && !hasToolbar()"
            :registry="tableExport"
          />
          <a-button
            v-if="canView"
            class="business-data-view__navigation"
            :aria-label="$t('deleted-data.open')"
            :disabled="busy || !!viewMode"
            :loading="opening"
            @click="openDeleted"
          >
            <template #icon><IconifyIcon icon="lucide:trash-2" /></template>
            {{ $t('deleted-data.open') }}
          </a-button>
          <slot name="extra"></slot>
        </div>
      </header>
      <DeletedDataPanel
        v-if="viewMode && canView"
        :mode="viewMode"
        :min-list-height="MIN_LIST_HEIGHT"
        :open="deleted"
        :title="pageTitle"
        :busy="busy"
        @close="closeDeleted"
        @closed="finishClose"
      >
        <ListPageToolbar class="mb-4">
          <template #search>
            <a-form layout="inline" @submit.prevent="search">
              <a-select
                v-if="availableResources.length > 1"
                v-model:value="selectedResource"
                :disabled="busy"
                :aria-label="$t('deleted-data.resource')"
                style="min-width: 200px"
                :options="
                  availableResources.map((key) => ({
                    value: key,
                    label: $t(`deleted-data.resources.${key}`),
                  }))
                "
              />
              <a-input
                v-model:value="keyword"
                :aria-label="$t('deleted-data.search')"
                :placeholder="$t('deleted-data.search')"
                :maxlength="200"
                style="width: 280px; max-width: 100%"
                allow-clear
                :disabled="busy"
              />
              <ListSearchActions
                :loading="loading"
                :disabled="busy"
                @reset="reset"
                @refresh="refresh"
              />
            </a-form>
          </template>
          <template #batch>
            <TableBatchActions
              v-if="canRestore || canPurge"
              :selected-count="selected.length"
              :busy="busy"
              @clear="clearSelection"
            >
              <a-button
                v-if="canRestore"
                :disabled="busy || selected.length === 0 || selectedRestoreBlocked"
                @click="mutate('restore', selected)"
              >
                {{ $t('deleted-data.restoreSelected') }}
              </a-button>
              <a-button
                v-if="canPurge"
                danger
                :disabled="busy || selected.length === 0 || selectedPurgeBlocked"
                @click="mutate('purge', selected)"
              >
                {{ $t('deleted-data.purgeSelected') }}
              </a-button>
            </TableBatchActions>
          </template>
        </ListPageToolbar>
        <a-table
          disable-export
          :columns="columns"
          :data-source="rows"
          :loading="loading"
          :pagination="{
            ...pagination,
            showSizeChanger: true,
            pageSizeOptions: ['10', '20', '50', '100'],
          }"
          :row-selection="rowSelection"
          row-key="id"
          :scroll="{ x: 'max-content' }"
          @change="changePage"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'deletedAt'">
              {{ formatDateTime(record.deletedAt) || '—' }}
            </template>
            <template v-else-if="column.key === 'action'">
              <TableRowActions
                :items="[
                  {
                    key: 'restore',
                    label: $t('deleted-data.restore'),
                    visible: Boolean(canRestore),
                    disabled: busy || Boolean(record.restoreBlockedReason),
                    title: reasonText(record.restoreBlockedReason),
                    run: () => mutate('restore', [record.id]),
                  },
                  {
                    key: 'purge',
                    label: $t('deleted-data.purge'),
                    visible: Boolean(canPurge),
                    danger: true,
                    disabled: busy || Boolean(record.purgeBlockedReason),
                    title: reasonText(record.purgeBlockedReason),
                    run: () => mutate('purge', [record.id]),
                  },
                ]"
              />
              <div
                v-if="record.restoreBlockedReason || record.purgeBlockedReason"
                class="text-xs text-muted-foreground"
                style="max-width: 320px; white-space: normal"
              >
                {{
                  [
                    ...new Set(
                      [record.restoreBlockedReason, record.purgeBlockedReason].filter(Boolean),
                    ),
                  ]
                    .map(reasonText)
                    .join('；')
                }}
              </div>
            </template>
          </template>
        </a-table>
      </DeletedDataPanel>
      <!-- 概览（如各队列的统计卡片）放在标题和筛选栏之间，筛选栏紧挨着它筛选的列表。 -->
      <div v-if="slots.summary" v-show="!inline" class="px-5 pt-4">
        <slot name="summary"></slot>
      </div>
      <ListPageToolbar v-if="hasToolbar()" v-show="!inline" class="px-5 py-4">
        <template v-if="slots.search" #search><slot name="search"></slot></template>
        <template v-if="slots.batch || exportSelection?.selectedCount" #batch>
          <slot name="batch">
            <TableBatchActions
              v-if="exportSelection"
              :selected-count="exportSelection.selectedCount"
              @clear="exportSelection.clearSelection"
            />
          </slot>
        </template>
        <template v-if="slots.actions || tableExport.available.value || listExport" #actions>
          <slot name="actions"></slot>
          <TableExportButton
            v-if="tableExport.available.value || listExport"
            :registry="tableExport"
            :list-export="listExport"
          />
        </template>
      </ListPageToolbar>
      <!--
          内容区的内边距由外框统一给：左右、底部 20px；有筛选栏时紧接筛选栏（筛选栏自带上下 16px），
          没有筛选栏时离标题区 16px。页面里不再自己包一层带内边距的容器。
        -->
      <div
        v-if="slots.default"
        v-show="!inline"
        class="business-data-view__body px-5 pb-5"
        :class="{ 'pt-4': !hasToolbar() }"
      >
        <slot></slot>
      </div>
    </section>
  </div>
</template>

<style scoped>
.business-data-view--fill,
.business-data-view:has(.app-table--main, .list-page-items) {
  display: flex;
  flex-direction: column;
  min-height: 100%;

  > .business-data-view__card,
  > .business-data-view__card > .business-data-view__body {
    display: flex;
    flex: 1 0 auto;
    flex-direction: column;
  }
}

.business-data-view__body {
  /* 权限容器与页签把表格上方工具栏之外的空间传给主表。 */
  &:deep(> .list-page-items),
  &:deep(> div:has(> .app-table--main)),
  &:deep(> .ant-tabs:has(.app-table--main)),
  &:deep(
    > .ant-tabs
      :is(.ant-tabs-content-holder, .ant-tabs-content, .ant-tabs-tabpane-active):has(
        .app-table--main
      )
  ) {
    display: flex;
    flex: 1 0 auto;
    flex-direction: column;
  }
}

/* 图库和流程列表独立分页，可滚动区只包括卡片或条目。 */
@media (width >= 768px) {
  .business-data-view--scroll .business-data-view__body :deep(> .list-page-items) {
    flex-basis: var(--list-min-height);
    height: 0;
    overflow-y: auto;
  }
}

.business-data-view__body :deep(> .list-page-items > .ant-spin-container:has(> .ant-empty)) {
  display: flex;
  flex: 1 0 auto;
  flex-direction: column;
  justify-content: center;
}

.business-data-view__navigation {
  display: inline-flex;
  align-items: center;
  justify-content: center;
}
</style>

<style>
/*
 * 撑满高度的页面切换内容时，会在「需要滚动」和「不需要滚动」之间来回变；滚动条一出一收，内容区就窄一截又宽回来，
 * 居中的内容跟着左右跳。这类页面打开时给布局的滚动容器固定留出滚动条的位置。
 */
[data-layout-region='scroll']:has(.business-data-view--fill, .app-table--main, .list-page-items) {
  scrollbar-gutter: stable;
}
</style>
