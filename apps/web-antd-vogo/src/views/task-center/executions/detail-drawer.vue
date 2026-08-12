<script lang="ts" setup>
import { computed, nextTick, onUnmounted, ref, watch } from 'vue';

import { getExecutionDetailApi, getExecutionLogsApi, type JobCenterApi } from '#/api/job-center';
import { $t } from '#/locales';

import { formatDuration, statusColor, statusText } from '../shared';

defineOptions({ name: 'TaskExecutionDetailDrawer' });

const props = defineProps<{ execution?: JobCenterApi.Execution }>();
const open = defineModel<boolean>('open', { default: false });

const logs = ref<JobCenterApi.ExecutionLog[]>([]);
const detail = ref<JobCenterApi.ExecutionDetail>();
const cursor = ref<string>();
const loading = ref(false);
const terminal = ref(false);
const terminalIdlePolls = ref(0);
const errorMessage = ref('');
const logContainer = ref<HTMLElement>();
const terminalGracePolls = 3;
let timer: ReturnType<typeof setInterval> | undefined;

const execution = computed(() => detail.value || props.execution);
const formattedResult = computed(() => {
  const result = detail.value?.result;
  if (!result || Object.keys(result).length === 0) return '';
  return JSON.stringify(result, null, 2);
});

function stopPolling() {
  if (timer) {
    clearInterval(timer);
    timer = undefined;
  }
}

async function scrollToBottom() {
  await nextTick();
  if (logContainer.value) logContainer.value.scrollTop = logContainer.value.scrollHeight;
}

async function loadLogs(force = false) {
  const executionId = props.execution?.id;
  if (!open.value || !executionId || loading.value || (terminal.value && !force)) return;
  loading.value = true;
  errorMessage.value = '';
  let hasMore = false;
  try {
    const result = await getExecutionLogsApi(executionId, cursor.value);
    if (!open.value || props.execution?.id !== executionId) return;
    logs.value.push(...result.items);
    cursor.value = result.nextCursor || cursor.value;
    hasMore = result.hasMore;
    if (result.terminal && !result.hasMore) {
      terminalIdlePolls.value = result.items.length === 0 ? terminalIdlePolls.value + 1 : 0;
      terminal.value = terminalIdlePolls.value >= terminalGracePolls;
    } else {
      terminalIdlePolls.value = 0;
      terminal.value = false;
    }
    if (terminal.value) stopPolling();
    await scrollToBottom();
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    loading.value = false;
  }
  if (hasMore) await loadLogs();
  if (force && !terminal.value && !timer) timer = setInterval(loadLogs, 2000);
}

async function loadDetail(executionId: string) {
  try {
    const result = await getExecutionDetailApi(executionId);
    if (open.value && props.execution?.id === executionId) detail.value = result;
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  }
}

function startPolling() {
  stopPolling();
  loadLogs();
  timer = setInterval(loadLogs, 2000);
}

watch(
  () => [open.value, props.execution?.id] as const,
  ([isOpen]) => {
    stopPolling();
    logs.value = [];
    detail.value = undefined;
    cursor.value = undefined;
    terminal.value = false;
    terminalIdlePolls.value = 0;
    errorMessage.value = '';
    if (isOpen && props.execution?.id) {
      loadDetail(props.execution.id);
      startPolling();
    }
  },
);

onUnmounted(stopPolling);
</script>

<template>
  <a-drawer v-model:open="open" :title="$t('task-center.executions.logs')" width="min(900px, 96vw)">
    <template v-if="execution">
      <a-descriptions :column="2" bordered size="small">
        <a-descriptions-item :label="$t('task-center.executions.job')">
          {{ execution.jobName }} · {{ execution.jobCode }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('task-center.common.status')">
          <a-tag :color="statusColor(execution.status)">{{ statusText(execution.status) }}</a-tag>
        </a-descriptions-item>
        <a-descriptions-item :label="$t('task-center.executions.startedAt')">
          {{ execution.startedAt || '-' }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('task-center.executions.duration')">
          {{ formatDuration(execution.durationMs) }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('task-center.executions.progress')">
          {{ execution.successShards + execution.failedShards }} / {{ execution.totalShards }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('task-center.executions.triggerType')">
          {{ $t(`task-center.options.trigger.${execution.triggerType}`) }}
        </a-descriptions-item>
        <a-descriptions-item
          v-if="execution.error"
          :label="$t('task-center.executions.error')"
          :span="2"
        >
          <pre class="m-0 whitespace-pre-wrap break-all text-red-500">{{ execution.error }}</pre>
        </a-descriptions-item>
      </a-descriptions>

      <a-collapse v-if="detail" class="mt-4" ghost>
        <a-collapse-panel key="result" :header="$t('task-center.executions.result')">
          <pre v-if="formattedResult" class="m-0 whitespace-pre-wrap break-all">{{
            formattedResult
          }}</pre>
          <span v-else>-</span>
        </a-collapse-panel>
        <a-collapse-panel key="shards" :header="$t('task-center.executions.shards')">
          <a-table
            :columns="[
              { dataIndex: 'shardIndex', title: '#', width: 65 },
              { dataIndex: 'agentName', title: 'Agent' },
              {
                dataIndex: 'currentAttempt',
                title: $t('task-center.executions.attempt'),
                width: 100,
              },
              { dataIndex: 'status', title: $t('task-center.common.status'), width: 110 },
              { dataIndex: 'error', title: $t('task-center.executions.error') },
            ]"
            :data-source="detail.shards"
            :pagination="false"
            row-key="id"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'status'">
                <a-tag :color="statusColor(record.status)">{{ statusText(record.status) }}</a-tag>
              </template>
            </template>
          </a-table>
        </a-collapse-panel>
        <a-collapse-panel key="attempts" :header="$t('task-center.executions.attempts')">
          <a-table
            :columns="[
              { dataIndex: 'attemptNo', title: '#', width: 65 },
              { dataIndex: 'agentId', title: 'Agent' },
              { dataIndex: 'status', title: $t('task-center.common.status'), width: 110 },
              { dataIndex: 'durationMs', title: $t('task-center.executions.duration'), width: 110 },
              { dataIndex: 'error', title: $t('task-center.executions.error') },
            ]"
            :data-source="detail.attempts"
            :pagination="false"
            row-key="id"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.dataIndex === 'status'">
                <a-tag :color="statusColor(record.status)">{{ statusText(record.status) }}</a-tag>
              </template>
              <template v-else-if="column.dataIndex === 'durationMs'">
                {{ formatDuration(record.durationMs) }}
              </template>
            </template>
          </a-table>
        </a-collapse-panel>
      </a-collapse>

      <a-alert v-if="errorMessage" class="my-4" :message="errorMessage" show-icon type="error" />

      <div class="mt-4 flex items-center justify-between">
        <strong>{{ $t('task-center.executions.logs') }}</strong>
        <a-space>
          <a-tag v-if="terminal" color="default">{{ $t('task-center.executions.logEnded') }}</a-tag>
          <a-button :loading="loading" size="small" @click="loadLogs(true)">
            {{ $t('task-center.common.refresh') }}
          </a-button>
        </a-space>
      </div>
      <div ref="logContainer" class="log-viewer mt-2">
        <template v-if="logs.length">
          <div v-for="item in logs" :key="item.seq" class="log-line">
            <span class="log-time">{{ item.loggedAt }}</span>
            <span class="log-shard">[{{ item.shardIndex }}:{{ item.attemptNo }}]</span>
            <span :class="`log-${item.level}`">{{ item.content }}</span>
          </div>
        </template>
        <a-empty v-else :description="$t('task-center.executions.waitingLogs')" />
      </div>
    </template>
    <a-empty v-else :description="$t('task-center.common.empty')" />
  </a-drawer>
</template>

<style scoped>
.log-viewer {
  height: calc(100vh - 330px);
  min-height: 280px;
  padding: 12px;
  overflow: auto;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  color: #c9d1d9;
  background: #0d1117;
  border-radius: 6px;
}

.log-line {
  min-width: max-content;
  line-height: 1.7;
  white-space: pre-wrap;
}

.log-time,
.log-shard {
  margin-right: 8px;
  color: #8b949e;
}

.log-error {
  color: #ff7b72;
}

.log-warn {
  color: #d29922;
}
</style>
