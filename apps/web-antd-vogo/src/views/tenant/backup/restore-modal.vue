<script lang="ts" setup>
import type { TenantBackupApi, TenantRestoreApi } from '#/api/platform/backup';

import { computed, onBeforeUnmount, ref, watch } from 'vue';

import { formatDateTime } from '@vben/utils';

import { message } from 'ant-design-vue';

import { getTenantRestoreListApi, restoreTenantBackupApi } from '#/api/platform/backup';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { joinList } from '#/utils/list-text';

import {
  hasUnfinishedRestore,
  isRetryingRestore,
  RESTORE_REFRESH_INTERVAL_MS,
} from './restore-tasks';

defineOptions({ name: 'TenantRestoreModal' });

const props = defineProps<{ record?: TenantBackupApi.Item }>();
const emit = defineEmits<{ restored: [] }>();
const open = defineModel<boolean>('open', { default: false });

const submitting = ref(false);
const tasks = ref<TenantRestoreApi.Item[]>([]);
let timer: ReturnType<typeof setTimeout> | undefined;

const statusMap = computed<Record<string, { color: string; text: string }>>(() => ({
  failed: { color: 'red', text: $t('tenant.common.failed') },
  queued: { color: 'blue', text: $t('tenant.backup.queued') },
  running: { color: 'orange', text: $t('tenant.backup.restoreRunning') },
  success: { color: 'green', text: $t('tenant.common.success') },
}));

const taskColumns = computed(() => [
  {
    align: 'right' as const,
    dataIndex: 'attempts',
    title: $t('tenant.backup.attempts'),
    width: 120,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'startedAt',
    title: $t('system.texts.startTime'),
    width: LIST_WIDTH.dateTime,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'finishedAt',
    title: $t('operations.export.fields.finishedAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'nextAttemptAt', title: $t('listColumns.retryAt'), width: LIST_WIDTH.dateTime },
  { dataIndex: 'error', title: $t('operations.common.error'), width: 280 },
  { key: 'renamed', title: $t('tenant.backup.restoreRenamed'), width: 220 },
  { key: 'status', title: $t('tenant.common.status'), width: 200 },
  {
    dataIndex: 'createdByName',
    title: $t('tenant.backup.memberRestore.createdBy'),
    width: LIST_WIDTH.actor,
  },
  { key: 'createdAt', title: $t('tenant.backup.submittedAt'), width: LIST_WIDTH.dateTime },
]);

function renamedAdmins(task: TenantRestoreApi.Item) {
  return joinList(task.renamedAdmins.map((admin) => `${admin.from} → ${admin.to}`));
}

function stopRefresh() {
  if (timer) clearTimeout(timer);
  timer = undefined;
}

async function loadTasks() {
  const record = props.record;
  if (!record) return;
  stopRefresh();
  const res = await getTenantRestoreListApi({ backupId: record.id, page: 1, pageSize: 20 });
  const wasRunning = hasUnfinishedRestore(tasks.value);
  tasks.value = res.items;
  if (wasRunning && !hasUnfinishedRestore(res.items)) emit('restored');
  if (open.value && hasUnfinishedRestore(res.items)) {
    timer = setTimeout(loadTasks, RESTORE_REFRESH_INTERVAL_MS);
  }
}

async function submit() {
  const record = props.record;
  if (!record) return;
  submitting.value = true;
  try {
    await restoreTenantBackupApi(record.id);
    message.success($t('tenant.backup.restoreQueued'));
    await loadTasks();
  } finally {
    submitting.value = false;
  }
}

watch(open, (value) => {
  if (value) {
    tasks.value = [];
    loadTasks();
  } else {
    stopRefresh();
  }
});

onBeforeUnmount(stopRefresh);
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    :confirm-loading="submitting"
    :ok-button-props="{ disabled: hasUnfinishedRestore(tasks) }"
    :ok-text="$t('tenant.backup.restoreStart')"
    :title="$t('tenant.backup.restoreTitle')"
    width="880px"
    @ok="submit"
  >
    <a-form layout="vertical">
      <a-form-item :label="$t('tenant.backup.sourceTenant')">
        <span class="font-mono" dir="ltr">{{ record?.tenantId }}</span>
      </a-form-item>
    </a-form>
    <a-alert class="mb-2" :message="$t('tenant.backup.restoreHint')" show-icon type="warning" />
    <a-alert
      class="mb-4"
      :message="$t('tenant.backup.restoreMaintenanceHint')"
      data-test="restore-maintenance-hint"
      show-icon
      type="info"
    />

    <div class="mb-2 font-medium">{{ $t('tenant.backup.restoreRecords') }}</div>
    <a-table
      :columns="taskColumns"
      :data-source="tasks"
      :locale="{ emptyText: $t('tenant.backup.restoreNoRecords') }"
      :pagination="false"
      :scroll="{ x: 900 }"
      row-key="id"
      size="small"
    >
      <template #bodyCell="{ column, record: task }">
        <template v-if="column.key === 'status'">
          <a-tag :color="statusMap[task.status]?.color || 'default'">
            {{ statusMap[task.status]?.text || task.status }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'nextAttemptAt'">
          {{ isRetryingRestore(task) ? formatDateTime(task.nextAttemptAt) : '—' }}
        </template>
        <template v-else-if="column.dataIndex === 'error'">
          <span :class="task.status === 'failed' ? 'text-red-500' : 'text-amber-600'">{{
            task.error || '—'
          }}</span>
        </template>
        <template v-else-if="column.key === 'renamed'">
          <div v-if="task.renamedAdmins.length" class="font-mono text-xs" dir="ltr">
            {{ renamedAdmins(task) }}
          </div>
          <span v-else class="text-muted-foreground">—</span>
        </template>
        <template v-else-if="column.key === 'createdAt'">
          {{ formatDateTime(task.createdAt) }}
        </template>
      </template>
    </a-table>
  </a-modal>
</template>
