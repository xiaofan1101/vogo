<script lang="ts" setup>
import type { JobCenterApi } from '#/api/job-center';

import { computed, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { getNodeRunningExecutionsApi } from '#/api/job-center';
import ListSearchActions from '#/components/list-search-actions.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { formatDuration, statusColor, statusText } from '#/views/task-center/shared';

/** Task Agent 节点的运行中任务：任务中心分给它、还没有结束的。 */
defineOptions({ name: 'TaskAgentRunning' });

const props = defineProps<{ nodeId: string }>();

// 列的可见性按执行记录的字段权限，不沿用外层节点的。
useFieldAccess('job-center:execution');
const router = useRouter();
const loading = ref(false);
const data = ref<JobCenterApi.NodeRunning>();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
// 输入中的条件点搜索才生效，翻页和刷新用已生效的。
const filters = reactive({
  keyword: '',
  status: undefined as JobCenterApi.NodeRunningParams['status'],
});
const applied = ref({ ...filters });
let requestNumber = 0;

const statusOptions = computed(() =>
  (['dispatching', 'running', 'cancelling'] as const).map((value) => ({
    label: statusText(value),
    value,
  })),
);

const columns = computed(() => [
  { dataIndex: 'jobName', title: $t('task-center.executions.job'), width: 220 },
  { dataIndex: 'executionId', title: $t('node-resources.executionId'), width: 200 },
  { dataIndex: 'shard', title: $t('task-center.executions.shard'), width: 90 },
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
  { dataIndex: 'status', title: $t('operations.common.status'), width: LIST_WIDTH.status },
]);

async function load(): Promise<void> {
  const current = ++requestNumber;
  loading.value = true;
  try {
    const result = await getNodeRunningExecutionsApi({
      keyword: applied.value.keyword.trim() || undefined,
      nodeId: props.nodeId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.status,
    });
    if (current !== requestNumber) return;
    // 任务跑完了，当前页可能已经没有内容，回到还有内容的最后一页。
    const lastPage = Math.max(1, Math.ceil(result.total / pagination.pageSize));
    if (pagination.current > lastPage) {
      pagination.current = lastPage;
      return await load();
    }
    data.value = result;
    pagination.total = result.total;
  } finally {
    if (current === requestNumber) loading.value = false;
  }
}

function search() {
  applied.value = { ...filters };
  pagination.current = 1;
  return load();
}

function reset() {
  Object.assign(filters, { keyword: '', status: undefined });
  return search();
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  return load();
}

function openExecution(executionId: string) {
  return router.push({ path: '/task-center/executions', query: { executionId } });
}

watch(
  () => props.nodeId,
  () => {
    data.value = undefined;
    reset();
  },
  { immediate: true },
);

defineExpose({ load });
</script>

<template>
  <section data-test="agent-node-running">
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <h3 class="m-0 text-base font-medium">{{ $t('node-resources.runningTasks') }}</h3>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item>
          <a-input
            v-model:value="filters.keyword"
            allow-clear
            :aria-label="$t('node-resources.searchTask')"
            class="!w-52"
            data-test="agent-node-running-keyword"
            :maxlength="100"
            :placeholder="$t('node-resources.searchTask')"
          />
        </a-form-item>
        <a-form-item>
          <a-select
            v-model:value="filters.status"
            allow-clear
            :aria-label="$t('operations.common.status')"
            class="!w-32"
            :options="statusOptions"
            :placeholder="$t('operations.common.status')"
          />
        </a-form-item>
        <a-form-item class="!me-0">
          <ListSearchActions :loading="loading" @refresh="load" @reset="reset" />
        </a-form-item>
      </a-form>
    </div>
    <a-table
      :columns="columns"
      :data-source="data?.items ?? []"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        showSizeChanger: true,
        total: pagination.total,
      }"
      row-key="id"
      :scroll="{ x: 'max-content' }"
      size="small"
      @change="tableChange"
    >
      <template #bodyCell="{ column, record }">
        <a-button
          v-if="column.dataIndex === 'executionId'"
          class="!px-0"
          size="small"
          type="link"
          @click="openExecution(record.executionId)"
        >
          <span dir="ltr">{{ record.executionId }}</span>
        </a-button>
        <span v-else-if="column.dataIndex === 'shard'" dir="ltr">#{{ record.shardIndex }}</span>
        <a-tag v-else-if="column.dataIndex === 'status'" :color="statusColor(record.status)">
          {{ statusText(record.status) }}
        </a-tag>
        <span v-else-if="column.dataIndex === 'durationMs'" dir="ltr">
          {{ formatDuration(record.durationMs) }}
        </span>
      </template>
      <template #emptyText>
        <a-empty v-if="!loading" :description="$t('node-resources.noRunningTasks')" />
      </template>
    </a-table>
    <p v-if="data?.hidden" class="mb-0 mt-2 text-sm text-muted-foreground">
      {{ $t('node-resources.hiddenTasks', { count: data.hidden }) }}
    </p>
  </section>
</template>
