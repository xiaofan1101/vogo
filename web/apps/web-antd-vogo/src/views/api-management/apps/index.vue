<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { APIApp, APIAppListParams, APIRegistration } from '#/api/open-api';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  deleteAPIAppsApi,
  getAPIAppsApi,
  getManagedAPIsApi,
  setAPIAppStatusApi,
} from '#/api/open-api';
import BusinessDataView from '#/components/business-data-view.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableCellTags from '#/components/table-cell-tags.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';

import AppDetail from './app-detail.vue';
import AppEditor from './app-editor.vue';
import AppReview from './app-review.vue';
import { appStateColor, appStateKey, hasPendingRequest } from './app-state';

defineOptions({ name: 'APIApps' });
const { hasAccessByCodes } = useAccess();
const t = (key: string) => $t(`api-management.${key}`);
const canManage = computed(() => hasAccessByCodes(['open-api:app:manage']));
const canReview = computed(() => hasAccessByCodes(['open-api:app:review']));
const loading = ref(false);
const rows = ref<APIApp[]>([]);
const registrations = ref<APIRegistration[]>([]);
const pendingCount = ref(0);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({
  keyword: '',
  ownerType: undefined as APIAppListParams['ownerType'],
  status: undefined as APIAppListParams['status'],
});
let loadVersion = 0;

async function load() {
  const version = ++loadVersion;
  loading.value = true;
  try {
    const result = await getAPIAppsApi({
      keyword: applied.value.searchForm.keyword || undefined,
      ownerType: applied.value.searchForm.ownerType,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.searchForm.status,
    });
    if (version !== loadVersion) return;
    rows.value = result.items;
    pagination.total = result.total;
    pendingCount.value = result.pendingCount;
  } finally {
    if (version === loadVersion) loading.value = false;
  }
}
async function loadRegistrations() {
  const { items } = await getManagedAPIsApi();
  registrations.value = items;
}
const { applied, refresh, search } = useListQuery({
  clearSelection: () => clearSelection(),
  filters: () => ({ searchForm }),
  load,
  pagination,
});
const apiName = (code: string) =>
  registrations.value.find((api) => api.code === code)?.name || code;
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: t('appName'),
    width: LIST_WIDTH.name,
  },
  { title: t('ownerType'), key: 'ownerType', width: 120 },
  { dataIndex: 'developerName', ellipsis: true, title: t('developer'), width: 180 },
  { title: t('grantedAPIs'), key: 'apiCodes', width: 260 },
  { dataIndex: 'activeTokens', title: t('activeTokens'), width: 120, align: 'right' as const },
  { title: t('lastUsedAt'), key: 'lastUsedAt', width: LIST_WIDTH.dateTime },
  { title: t('status'), key: 'status', width: 140 },
  { title: t('createdAt'), key: 'createdAt', width: LIST_WIDTH.dateTime },
  createActionColumn(3),
]);
const {
  allSelected,
  clearSelection,
  handleBatchAction,
  loadingAction,
  rowSelection,
  selectedRows,
} = useTableBatchSelection<APIApp>({ onSuccess: load });
// 待审批、已驳回的应用只能经审批改状态，批量启停时排除它们。
const reviewable = (row: APIApp) => row.status === 'pending' || row.status === 'rejected';
const batchActions = computed(() =>
  canManage.value
    ? [
        {
          key: 'enable',
          label: t('enable'),
          disabled: !allSelected((row) => !reviewable(row)),
          run: () => handleBatchAction(() => setAPIAppStatusApi(selectedIds(), 'active')),
        },
        {
          key: 'disable',
          label: t('disable'),
          disabled: !allSelected((row) => !reviewable(row)),
          run: () => handleBatchAction(() => setAPIAppStatusApi(selectedIds(), 'disabled')),
        },
        {
          key: 'remove',
          label: $t('operations.common.batchDelete'),
          danger: true,
          confirm: $t('api-management.batchDeleteAppsConfirm', {
            count: selectedRows.value.length,
          }),
          run: () => handleBatchAction(() => deleteAPIAppsApi(selectedIds())),
        },
      ]
    : [],
);
const selectedIds = () => selectedRows.value.map((row) => row.id);

const editorOpen = ref(false);
const editorRecord = ref<APIApp>();
const reviewOpen = ref(false);
const reviewRecord = ref<APIApp>();
const detailOpen = ref(false);
const detailId = ref('');
function openEditor(record?: APIApp) {
  editorRecord.value = record;
  editorOpen.value = true;
}
function openReview(record: APIApp) {
  reviewRecord.value = record;
  reviewOpen.value = true;
}
function openDetail(record: APIApp) {
  detailId.value = record.id;
  detailOpen.value = true;
}
function remove(record: APIApp) {
  Modal.confirm({
    title: t('deleteAppTitle'),
    content: t('deleteAppHelp'),
    okButtonProps: { danger: true },
    onOk: async () => {
      await deleteAPIAppsApi([record.id]);
      clearSelection();
      message.success(t('saved'));
      await refresh();
    },
  });
}
async function toggle(record: APIApp) {
  await setAPIAppStatusApi([record.id], record.status === 'active' ? 'disabled' : 'active');
  message.success(t('saved'));
  await refresh();
}
function reset() {
  searchForm.keyword = '';
  searchForm.ownerType = undefined;
  searchForm.status = undefined;
  search();
}
function handleTableChange(page: TablePaginationConfig) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? pagination.pageSize;
  void load();
}
function showPending() {
  searchForm.status = 'requested';
  search();
}
onMounted(() => {
  void load();
  void loadRegistrations();
});
</script>
<template>
  <BusinessDataView :description="t('appsDescription')" :title="t('apps')">
    <template #extra>
      <ListCreateButton v-if="canManage" @click="openEditor()">{{ t('newApp') }}</ListCreateButton>
    </template>
    <template v-if="canManage" #batch>
      <TableBatchActions
        :actions="batchActions"
        :busy="loading"
        :loading-action="loadingAction"
        :selected-count="selectedRows.length"
        @clear="clearSelection"
      />
    </template>
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="$t('listFilter.keyword')">
          <a-input
            v-model:value="searchForm.keyword"
            allow-clear
            :placeholder="t('appSearch')"
            style="width: 240px"
          />
        </a-form-item>
        <a-form-item :label="t('status')">
          <a-select
            v-model:value="searchForm.status"
            allow-clear
            :placeholder="t('allStatus')"
            style="width: 160px"
            :options="[
              { label: t('appStates.requested'), value: 'requested' },
              { label: t('appStates.pending'), value: 'pending' },
              { label: t('appStates.active'), value: 'active' },
              { label: t('appStates.disabled'), value: 'disabled' },
              { label: t('appStates.rejected'), value: 'rejected' },
            ]"
          />
        </a-form-item>
        <a-form-item :label="t('ownerType')">
          <a-select
            v-model:value="searchForm.ownerType"
            allow-clear
            :placeholder="t('allOwners')"
            style="width: 150px"
            :options="[
              { label: t('owners.tenant'), value: 'tenant' },
              { label: t('owners.developer'), value: 'developer' },
            ]"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-alert v-if="canReview && pendingCount > 0" class="mb-4" type="warning" show-icon>
      <template #message>
        {{ $t('api-management.pendingRequests', { count: pendingCount }) }}
        <a-button type="link" size="small" @click="showPending">{{ t('showPending') }}</a-button>
      </template>
    </a-alert>
    <a-table
      :row-selection="canManage ? rowSelection : undefined"
      :loading="loading"
      :columns="columns"
      :data-source="rows"
      row-key="id"
      :scroll="{ x: 'max-content' }"
      :pagination="pagination"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'ownerType'">
          <a-tag :color="record.ownerType === 'developer' ? 'purple' : 'blue'">
            {{ t(`owners.${record.ownerType}`) }}
          </a-tag>
        </template>
        <template v-else-if="column.key === 'status'">
          <a-tag :color="appStateColor(record as APIApp)">{{
            t(appStateKey(record as APIApp))
          }}</a-tag>
        </template>
        <template v-else-if="column.key === 'apiCodes'">
          <TableCellTags :items="record.apiCodes.map(apiName)" />
        </template>
        <template v-else-if="column.key === 'lastUsedAt'">
          {{ formatDateTime(record.lastUsedAt) || '—' }}
        </template>
        <template v-else-if="column.key === 'createdAt'">
          {{ formatDateTime(record.createdAt) }}
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            { key: 'detail', label: t('details'), run: () => openDetail(record as APIApp) },
            {
              key: 'review',
              label: t('review'),
              visible: canReview && hasPendingRequest(record as APIApp),
              run: () => openReview(record as APIApp),
            },
            {
              key: 'edit',
              label: t('edit'),
              visible: canManage,
              run: () => openEditor(record as APIApp),
            },
            {
              key: 'toggle',
              label: t(record.status === 'active' ? 'disable' : 'enable'),
              visible: canManage && !reviewable(record as APIApp),
              run: () => toggle(record as APIApp),
            },
            {
              key: 'remove',
              label: t('delete'),
              visible: canManage,
              danger: true,
              run: () => remove(record as APIApp),
            },
          ]"
        />
      </template>
    </a-table>
    <AppEditor
      v-model:open="editorOpen"
      :record="editorRecord"
      :registrations="registrations"
      @success="refresh"
    />
    <AppReview
      v-model:open="reviewOpen"
      :record="reviewRecord"
      :registrations="registrations"
      @success="refresh"
    />
    <AppDetail
      v-model:open="detailOpen"
      :app-id="detailId"
      :registrations="registrations"
      @changed="refresh"
    />
  </BusinessDataView>
</template>
