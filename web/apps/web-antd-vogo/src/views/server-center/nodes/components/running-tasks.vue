<script lang="ts" setup>
import type { ServerCenterApi } from '#/api/server-center';

import { computed, ref, watch } from 'vue';

import { getServerNodeRunningTasksApi } from '#/api/server-center';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { formatDuration } from '#/views/task-center/shared';

/** Server 节点的运行中任务：正在这台上执行的定时任务。任务中心的任务由 Agent 执行，不在这里。 */
defineOptions({ name: 'ServerNodeRunningTasks' });

const props = defineProps<{ instanceId: string; nodeId: number }>();

useFieldAccess('system:cron-log');
const loading = ref(false);
const items = ref<ServerCenterApi.RunningTask[]>([]);
let requestNumber = 0;

const columns = computed(() => [
  { dataIndex: 'taskName', title: $t('node-resources.scheduledTask'), width: 260 },
  { dataIndex: 'triggerKind', title: $t('node-resources.triggerKind'), width: 110 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'startedAt',
    title: $t('task-center.executions.startedAt'),
    width: LIST_WIDTH.dateTime,
  },
  {
    align: 'right' as const,
    dataIndex: 'durationMs',
    title: $t('node-resources.elapsed'),
    width: 110,
  },
]);

async function load() {
  const current = ++requestNumber;
  loading.value = true;
  try {
    const result = await getServerNodeRunningTasksApi({
      instanceId: props.instanceId,
      nodeId: props.nodeId,
    });
    if (current === requestNumber) items.value = result.items;
  } finally {
    if (current === requestNumber) loading.value = false;
  }
}

watch(
  [() => props.nodeId, () => props.instanceId],
  () => {
    items.value = [];
    load();
  },
  { immediate: true },
);

defineExpose({ load });
</script>

<template>
  <section data-test="server-node-running">
    <h3 class="mb-3 mt-0 text-base font-medium">{{ $t('node-resources.runningTasks') }}</h3>
    <a-table
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="false"
      row-key="id"
      :scroll="{ x: 'max-content' }"
      size="small"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'triggerKind' && record.triggerKind">
          {{ $t(`node-resources.triggerKinds.${record.triggerKind}`) }}
        </template>
        <span v-else-if="column.dataIndex === 'durationMs'" dir="ltr">
          {{ formatDuration(record.durationMs) }}
        </span>
      </template>
      <template #emptyText>
        <a-empty v-if="!loading" :description="$t('node-resources.noRunningTasks')" />
      </template>
    </a-table>
  </section>
</template>
