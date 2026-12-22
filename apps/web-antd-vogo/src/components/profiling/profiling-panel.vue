<script lang="ts" setup>
import type { ProfilingApi } from '#/api/profiling';

import { computed, onBeforeUnmount, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message, Modal } from 'ant-design-vue';

import { deleteProfilingApi, downloadProfilingApi, getProfilingListApi } from '#/api/profiling';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableCellTags from '#/components/table-cell-tags.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { formatFileSize } from '#/utils/format-file-size';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { saveStoredFileDownload } from '#/utils/stored-file-download';

import AnalysisDrawer from './analysis-drawer.vue';
import CollectDialog from './collect-dialog.vue';
import {
  ACTIVE_STATUSES,
  bundleFileName,
  formatProfilingTime,
  profileTypeLabel,
  STATUS_COLORS,
  statusLabel,
  t,
  windowSummary,
} from './options';

defineOptions({ name: 'ProfilingPanel' });

const props = defineProps<{ scope: ProfilingApi.Scope }>();

/** 有等待或采集中的记录时每 3 秒刷新一次列表。 */
const POLL_INTERVAL_MS = 3000;

/** 两个性能诊断页的权限码：Server中心（Server）和 Agent中心（Agent）。 */
const PERMISSION_PREFIXES: Record<ProfilingApi.Scope, string> = {
  agent: 'agent-manager:profiling',
  server: 'server-center:profiling',
};

const loading = ref(false);
const rows = ref<ProfilingApi.Item[]>([]);
const selectedIds = ref<string[]>([]);
const downloadingId = ref('');
const collectOpen = ref(false);
const analysisOpen = ref(false);
const analysisRecord = ref<ProfilingApi.Item>();

function openAnalysis(record: ProfilingApi.Item) {
  analysisRecord.value = record;
  analysisOpen.value = true;
}
let pollTimer: ReturnType<typeof setTimeout> | undefined;

const codes = computed(() => {
  const prefix = PERMISSION_PREFIXES[props.scope];
  return { collect: `${prefix}:collect`, delete: `${prefix}:delete`, list: `${prefix}:list` };
});

const { hasAccessByCodes } = useAccess();
const canDelete = computed(() => hasAccessByCodes([codes.value.delete]));
const columns = computed(() => [
  { key: 'target', title: t(`target.${props.scope}`), width: 240 },
  { dataIndex: 'profileTypes', title: t('profileTypes'), width: 300 },
  { dataIndex: 'seconds', title: t('seconds'), width: 165 },
  { key: 'size', title: t('size'), width: 110 },
  { key: 'expiresAt', title: t('expiresAt'), width: LIST_WIDTH.dateTime },
  { key: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
  { dataIndex: 'error', title: $t('operations.common.error'), width: 260 },
  { dataIndex: 'createdByName', title: $t('operations.common.createdBy'), width: LIST_WIDTH.actor },
  { key: 'createdAt', title: $t('operations.common.createdAt'), width: LIST_WIDTH.dateTime },
  createActionColumn(3),
]);

const rowSelection = computed(() => ({
  preserveSelectedRowKeys: true,
  onChange: (keys: (number | string)[]) => {
    selectedIds.value = keys.map(String);
  },
  selectedRowKeys: selectedIds.value,
}));

// 离开页面时还没返回的请求，返回后不能再挂上定时器：否则只要还有进行中的记录，离开后也会一直每 3 秒请求一次。
let unmounted = false;

function schedulePoll() {
  clearTimeout(pollTimer);
  pollTimer = undefined;
  if (!unmounted && rows.value.some((row) => ACTIVE_STATUSES.has(row.status))) {
    pollTimer = setTimeout(() => void loadData(true), POLL_INTERVAL_MS);
  }
}

async function loadData(silent = false) {
  if (!silent) loading.value = true;
  try {
    const data = await getProfilingListApi(props.scope);
    rows.value = data.items;
    const ids = new Set(data.items.map((item) => item.id));
    selectedIds.value = selectedIds.value.filter((id) => ids.has(id));
  } finally {
    loading.value = false;
    schedulePoll();
  }
}

function refresh() {
  selectedIds.value = [];
  return loadData();
}

/** 「查看」「下载」的状态：等待和采集中先显示成不可点并说明原因，完成后可点；失败、超时没有文件，不显示。 */
function resultAction(record: ProfilingApi.Item) {
  const active = ACTIVE_STATUSES.has(record.status);
  return {
    disabled: active,
    title: active ? t('resultPending') : undefined,
    visible: active || record.status === 'done',
  };
}

async function download(record: ProfilingApi.Item) {
  downloadingId.value = record.id;
  try {
    const blob = await downloadProfilingApi(props.scope, record.id);
    await saveStoredFileDownload(blob, bundleFileName(props.scope, record));
  } finally {
    downloadingId.value = '';
  }
}

function confirmDelete(ids: string[]) {
  Modal.confirm({
    content:
      ids.length === 1
        ? t('deleteConfirm')
        : $t('operations.common.batchDeleteConfirm', { count: ids.length }),
    okButtonProps: { danger: true },
    title: $t('operations.common.confirm'),
    async onOk() {
      await deleteProfilingApi(props.scope, ids);
      message.success($t('operations.common.operationSuccess'));
      selectedIds.value = selectedIds.value.filter((id) => !ids.includes(id));
      await loadData();
    },
  });
}

onMounted(() => void loadData());
onBeforeUnmount(() => {
  unmounted = true;
  clearTimeout(pollTimer);
});
</script>

<template>
  <div v-access:code="codes.list" data-test="profiling-panel">
    <div class="mb-3 flex flex-wrap items-center justify-end gap-2">
      <TableBatchActions
        v-if="canDelete"
        class="me-auto"
        :selected-count="selectedIds.length"
        :busy="loading"
        @clear="selectedIds = []"
      >
        <template #default="{ disabled }">
          <a-button
            danger
            data-test="profiling-batch-delete"
            :disabled="disabled"
            @click="confirmDelete(selectedIds)"
          >
            {{ $t('operations.common.batchDelete') }}
          </a-button>
        </template>
      </TableBatchActions>
      <a-button :loading="loading" @click="refresh">{{ $t('common.refresh') }}</a-button>
      <a-button
        v-access:code="codes.collect"
        data-test="profiling-collect"
        type="primary"
        @click="collectOpen = true"
      >
        {{ t('collect') }}
      </a-button>
    </div>
    <a-table
      :columns="columns"
      :data-source="rows"
      :loading="loading"
      :pagination="{ defaultPageSize: 20, showSizeChanger: true }"
      row-key="id"
      :row-selection="canDelete ? rowSelection : undefined"
      :scroll="{ x: 'max-content' }"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'target'">
          {{ record.targetName }}
        </template>
        <template v-else-if="column.dataIndex === 'profileTypes'">
          <TableCellTags :items="record.profileTypes?.map(profileTypeLabel)" />
        </template>
        <template v-else-if="column.dataIndex === 'seconds'">
          {{ windowSummary(record as ProfilingApi.Item) || '—' }}
        </template>
        <template v-else-if="column.key === 'status'">
          <a-tag
            :color="STATUS_COLORS[record.status as ProfilingApi.Status]"
            data-test="profiling-status"
          >
            {{ statusLabel(record.status) }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'error'">
          <a-tooltip v-if="record.error" :title="record.error">
            <div class="truncate text-destructive" data-test="profiling-error">
              {{ record.error }}
            </div>
          </a-tooltip>
          <template v-else>—</template>
        </template>
        <template v-else-if="column.key === 'size'">
          {{ record.status === 'done' ? formatFileSize(record.size) : '—' }}
        </template>
        <template v-else-if="column.key === 'createdAt'">
          {{ formatProfilingTime(record.createdAt) }}
        </template>
        <template v-else-if="column.key === 'expiresAt'">
          {{ formatProfilingTime(record.expiresAt) }}
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'analysisDrawer',
              label: t('view'),
              ...resultAction(record as ProfilingApi.Item),
              testId: 'profiling-view',
              run: () => openAnalysis(record as ProfilingApi.Item),
            },
            {
              key: 'download',
              label: $t('operations.common.download'),
              ...resultAction(record as ProfilingApi.Item),
              loading: downloadingId === record.id,
              run: () => download(record as ProfilingApi.Item),
            },
            {
              key: 'confirmDelete',
              label: $t('operations.common.delete'),
              access: codes.delete,
              danger: true,
              run: () => confirmDelete([record.id]),
            },
          ]"
        />
      </template>
    </a-table>
    <CollectDialog v-model:open="collectOpen" :scope="scope" @collected="loadData()" />
    <AnalysisDrawer
      v-model:open="analysisOpen"
      :profile="analysisRecord"
      :scope="scope"
      @download="download"
    />
  </div>
</template>
