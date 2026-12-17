<script lang="ts" setup>
import type { TenantBackupApi, TenantMemberRestoreApi } from '#/api/platform/backup';

import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue';

import { formatDateTime } from '@vben/utils';

import { message } from 'ant-design-vue';

import {
  createMemberRestoreApi,
  getMemberRestoreDetailApi,
  getMemberRestoreListApi,
} from '#/api/platform/backup';
import TableRowActions from '#/components/table-row-actions.vue';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'TenantMemberRestoreModal' });

const props = defineProps<{ record?: TenantBackupApi.Item }>();
const open = defineModel<boolean>('open', { default: false });

/** 一次最多指定的会员数，和后端一致 */
const MAX_MEMBER_IDS = 1000;
/** 全角逗号（U+FF0C，十进制 65292），按码位写 */
const FULL_WIDTH_COMMA = String.fromCodePoint(65_292);
/** 有排队或进行中的任务时刷新进度的间隔 */
const REFRESH_INTERVAL_MS = 3000;

const form = reactive({ memberIds: '', scope: 'members' as TenantMemberRestoreApi.Scope });
const submitting = ref(false);
const tasks = ref<TenantMemberRestoreApi.Item[]>([]);
const detail = ref<TenantMemberRestoreApi.Detail>();
const detailOpen = ref(false);
let timer: ReturnType<typeof setTimeout> | undefined;

const statusMap = computed<Record<string, { color: string; text: string }>>(() => ({
  failed: { color: 'red', text: $t('tenant.common.failed') },
  queued: { color: 'blue', text: $t('tenant.backup.queued') },
  running: { color: 'orange', text: $t('tenant.backup.running') },
  success: { color: 'green', text: $t('tenant.common.success') },
}));

const taskColumns = computed(() => [
  { key: 'scope', dataIndex: 'scope', title: $t('tenant.backup.memberRestore.scope'), width: 240 },
  {
    align: 'right' as const,
    dataIndex: 'memberCount',
    title: $t('listColumns.selectedMembers'),
    width: 150,
  },
  {
    align: 'right' as const,
    dataIndex: 'processedCount',
    title: $t('listColumns.processed'),
    width: 120,
  },
  {
    align: 'right' as const,
    dataIndex: 'totalCount',
    title: $t('operations.queue.total'),
    width: 120,
  },
  {
    align: 'right' as const,
    dataIndex: 'restoredCount',
    title: $t('listColumns.restored'),
    width: 120,
  },
  {
    align: 'right' as const,
    dataIndex: 'skippedCount',
    title: $t('listColumns.skipped'),
    width: 120,
  },
  { dataIndex: 'error', title: $t('operations.common.error'), width: 260 },
  { key: 'status', title: $t('tenant.common.status'), width: 160 },
  {
    dataIndex: 'createdByName',
    title: $t('tenant.backup.memberRestore.createdBy'),
    width: LIST_WIDTH.actor,
  },
  { key: 'createdAt', title: $t('tenant.backup.submittedAt'), width: LIST_WIDTH.dateTime },
  createActionColumn(1, 110),
]);

const skipColumns = computed(() => [
  {
    dataIndex: 'memberId',
    title: $t('tenant.backup.memberRestore.memberId'),
    width: LIST_WIDTH.id,
  },
  { key: 'column', title: $t('tenant.backup.memberRestore.column'), width: 110 },
  { dataIndex: 'reason', title: $t('tenant.backup.memberRestore.reason'), width: 360 },
]);

function columnLabel(column: string) {
  return column
    ? $t(`tenant.backup.memberRestore.columns.${column}`)
    : $t('tenant.backup.memberRestore.wholeMember');
}

/** 会员编号之间可以用空白、半角逗号或全角逗号分隔 */
function parseMemberIds(text: string) {
  return [
    ...new Set(
      text
        .replaceAll(FULL_WIDTH_COMMA, ',')
        .split(/[\s,]+/)
        .filter(Boolean),
    ),
  ];
}

function stopRefresh() {
  if (timer) clearTimeout(timer);
  timer = undefined;
}

async function loadTasks() {
  const record = props.record;
  if (!record) return;
  stopRefresh();
  const res = await getMemberRestoreListApi({ backupId: record.id, page: 1, pageSize: 20 });
  tasks.value = res.items;
  if (open.value && res.items.some((item) => ['queued', 'running'].includes(item.status))) {
    timer = setTimeout(loadTasks, REFRESH_INTERVAL_MS);
  }
}

async function submit() {
  const record = props.record;
  if (!record) return;
  const memberIds = form.scope === 'members' ? parseMemberIds(form.memberIds) : [];
  if (form.scope === 'members' && memberIds.length === 0) {
    message.warning($t('tenant.backup.memberRestore.memberIdsRequired'));
    return;
  }
  if (memberIds.length > MAX_MEMBER_IDS) {
    message.warning($t('tenant.backup.memberRestore.memberIdsTooMany'));
    return;
  }
  submitting.value = true;
  try {
    await createMemberRestoreApi({ backupId: record.id, memberIds, scope: form.scope });
    message.success($t('tenant.backup.memberRestore.started'));
    form.memberIds = '';
    await loadTasks();
  } finally {
    submitting.value = false;
  }
}

async function showDetail(task: TenantMemberRestoreApi.Item) {
  detail.value = await getMemberRestoreDetailApi(task.id);
  detailOpen.value = true;
}

watch(open, (value) => {
  if (value) {
    form.memberIds = '';
    form.scope = 'members';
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
    :ok-text="$t('tenant.backup.memberRestore.start')"
    :title="$t('tenant.backup.memberRestore.title')"
    width="880px"
    @ok="submit"
  >
    <a-alert class="mb-2" :message="$t('tenant.backup.memberRestore.hint')" show-icon type="info" />
    <a-alert
      class="mb-4"
      :message="$t('tenant.backup.memberRestore.maintenanceHint')"
      data-test="member-restore-maintenance-hint"
      show-icon
      type="warning"
    />
    <a-form layout="vertical">
      <a-form-item :label="$t('tenant.backup.sourceTenant')">
        <span class="font-mono">{{ record?.tenantId }}</span>
      </a-form-item>
      <a-form-item :label="$t('tenant.backup.memberRestore.scope')">
        <a-radio-group v-model:value="form.scope">
          <a-radio value="members">{{ $t('tenant.backup.memberRestore.scopeMembers') }}</a-radio>
          <a-radio value="changed">{{ $t('tenant.backup.memberRestore.scopeChanged') }}</a-radio>
        </a-radio-group>
      </a-form-item>
      <a-form-item
        v-if="form.scope === 'members'"
        :label="$t('tenant.backup.memberRestore.memberIds')"
        required
      >
        <a-textarea
          v-model:value="form.memberIds"
          :placeholder="$t('tenant.backup.memberRestore.memberIdsPlaceholder')"
          :rows="4"
        />
      </a-form-item>
    </a-form>

    <div class="mb-2 font-medium">{{ $t('tenant.backup.memberRestore.records') }}</div>
    <a-table
      :columns="taskColumns"
      :data-source="tasks"
      :pagination="false"
      :scroll="{ x: 940 }"
      row-key="id"
      size="small"
    >
      <template #bodyCell="{ column, record: task }">
        <template v-if="column.key === 'createdAt'">
          {{ formatDateTime(task.createdAt) }}
        </template>
        <template v-else-if="column.key === 'scope'">
          {{
            task.scope === 'members'
              ? $t('tenant.backup.memberRestore.scopeMembers')
              : $t('tenant.backup.memberRestore.scopeChanged')
          }}
        </template>
        <template v-else-if="column.dataIndex === 'memberCount'">
          {{ task.scope === 'members' ? task.memberCount : '—' }}
        </template>
        <template v-else-if="column.key === 'status'">
          <a-tag :color="statusMap[task.status]?.color || 'default'">
            {{ statusMap[task.status]?.text || task.status }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'error'">
          <span class="text-red-500">{{ task.error || '—' }}</span>
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'showDetail',
              label: $t('tenant.backup.memberRestore.viewSkips'),
              run: () => showDetail(task),
            },
          ]"
        />
      </template>
    </a-table>

    <a-modal
      v-model:open="detailOpen"
      :footer="null"
      :title="$t('tenant.backup.memberRestore.skips')"
      width="760px"
    >
      <div
        v-if="detail && detail.skippedCount > detail.skips.length"
        class="mb-2 text-xs text-muted-foreground"
      >
        {{ $t('tenant.backup.memberRestore.skipsLimit') }}
      </div>
      <a-table
        :columns="skipColumns"
        :data-source="detail?.skips || []"
        :locale="{ emptyText: $t('tenant.backup.memberRestore.noSkips') }"
        :pagination="{ pageSize: 20 }"
        :row-key="(skip: TenantMemberRestoreApi.Skip) => `${skip.memberId}-${skip.column}`"
        :scroll="{ x: 700 }"
        size="small"
      >
        <template #bodyCell="{ column, record: skip }">
          <template v-if="column.key === 'column'">{{ columnLabel(skip.column) }}</template>
        </template>
      </a-table>
    </a-modal>
  </a-modal>
</template>
