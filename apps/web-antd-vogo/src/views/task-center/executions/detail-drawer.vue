<script lang="ts" setup>
import { computed, nextTick, onUnmounted, ref, watch } from 'vue';

import {
  getExecutionDetailApi,
  getExecutionLogsApi,
  getExecutionShardResultApi,
  type JobCenterApi,
  subscribeExecutionLogsApi,
} from '#/api/job-center';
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
const streamMode = ref<'polling' | 'stream'>('stream');
const errorMessage = ref('');
const logContainer = ref<HTMLElement>();
let timer: ReturnType<typeof setInterval> | undefined;
let streamAbort: AbortController | undefined;

const execution = computed(() => detail.value || props.execution);
const formattedResult = computed(() => {
  const result = detail.value?.result;
  if (!result || Object.keys(result).length === 0) return '';
  return JSON.stringify(result, null, 2);
});

const shardResultOpen = ref(false);
const shardResultLoading = ref(false);
const shardResult = ref<JobCenterApi.ExecutionShardResult>();
const formattedShardResult = computed(() => {
  const result = shardResult.value?.result;
  if (!result || Object.keys(result).length === 0) return '';
  return JSON.stringify(result, null, 2);
});

// 每次打开分片结果递增序号；先发后到的旧响应不能覆盖当前分片的结果、错误和加载状态。
let shardResultRequestSeq = 0;

// 执行结果只保留各分片的截断摘要，完整输出按分片单独读取。
async function openShardResult(shardId: string) {
  const executionId = props.execution?.id;
  if (!executionId) return;
  const requestSeq = ++shardResultRequestSeq;
  const isCurrentRequest = () => requestSeq === shardResultRequestSeq;
  shardResult.value = undefined;
  shardResultOpen.value = true;
  shardResultLoading.value = true;
  try {
    const result = await getExecutionShardResultApi(executionId, shardId);
    if (isCurrentRequest() && shardResultOpen.value && props.execution?.id === executionId) {
      shardResult.value = result;
    }
  } catch {
    if (isCurrentRequest()) errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    if (isCurrentRequest()) shardResultLoading.value = false;
  }
}

function executionLogKey(item: JobCenterApi.ExecutionLog) {
  return `${props.execution?.id}:${item.shardIndex}:${item.attemptNo}:${item.seq}`;
}

function stopPolling() {
  streamAbort?.abort();
  streamAbort = undefined;
  if (timer) {
    clearInterval(timer);
    timer = undefined;
  }
}

async function scrollToBottom() {
  await nextTick();
  if (logContainer.value) logContainer.value.scrollTop = logContainer.value.scrollHeight;
}

async function loadLogs() {
  const executionId = props.execution?.id;
  if (!open.value || !executionId || loading.value) return;
  loading.value = true;
  errorMessage.value = '';
  let hasMore = false;
  try {
    const result = await getExecutionLogsApi(executionId, cursor.value);
    if (!open.value || props.execution?.id !== executionId) return;
    logs.value.push(...result.items);
    cursor.value = result.nextCursor || cursor.value;
    hasMore = result.hasMore;
    terminal.value = result.terminal && !result.hasMore;
    await scrollToBottom();
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    loading.value = false;
  }
  if (hasMore) await loadLogs();
}

async function loadDetail(executionId: string) {
  try {
    const result = await getExecutionDetailApi(executionId);
    if (open.value && props.execution?.id === executionId) detail.value = result;
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  }
}

async function loadSnapshot() {
  const executionId = props.execution?.id;
  if (!open.value || !executionId) return;
  await Promise.all([loadDetail(executionId), loadLogs()]);
}

function startPollingFallback() {
  streamMode.value = 'polling';
  if (!timer) timer = setInterval(() => void loadSnapshot(), 2000);
}

function startStreaming() {
  stopPolling();
  streamMode.value = 'stream';
  void loadSnapshot();
  const executionId = props.execution?.id;
  if (!executionId) return;
  const controller = new AbortController();
  streamAbort = controller;
  void subscribeExecutionLogsApi(executionId, () => void loadSnapshot(), controller.signal).catch(
    () => {
      if (!controller.signal.aborted && open.value && props.execution?.id === executionId) {
        streamAbort = undefined;
        startPollingFallback();
      }
    },
  );
}

watch(
  () => [open.value, props.execution?.id] as const,
  ([isOpen]) => {
    stopPolling();
    logs.value = [];
    detail.value = undefined;
    cursor.value = undefined;
    terminal.value = false;
    streamMode.value = 'stream';
    errorMessage.value = '';
    if (isOpen && props.execution?.id) {
      startStreaming();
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
            :scroll="{ x: 'max-content' }"
            :columns="[
              { dataIndex: 'shardIndex', title: '#', width: 65 },
              { dataIndex: 'agentName', title: 'Agent' },
              {
                dataIndex: 'currentAttempt',
                title: $t('task-center.executions.attempt'),
                width: 100,
              },
              { dataIndex: 'error', title: $t('task-center.executions.error') },
              { key: 'shardResult', title: $t('task-center.executions.shardResult'), width: 110 },
              { dataIndex: 'status', title: $t('task-center.common.status'), width: 110 },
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
              <template v-else-if="column.key === 'shardResult'">
                <a-button size="small" type="link" @click="openShardResult(record.id)">
                  {{ $t('task-center.executions.viewShardResult') }}
                </a-button>
              </template>
            </template>
          </a-table>
        </a-collapse-panel>
        <a-collapse-panel key="attempts" :header="$t('task-center.executions.attempts')">
          <a-table
            :scroll="{ x: 'max-content' }"
            :columns="[
              { dataIndex: 'attemptNo', title: '#', width: 65 },
              { dataIndex: 'agentId', title: 'Agent' },
              { dataIndex: 'durationMs', title: $t('task-center.executions.duration'), width: 110 },
              { dataIndex: 'error', title: $t('task-center.executions.error') },
              { dataIndex: 'status', title: $t('task-center.common.status'), width: 110 },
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
          <a-tag :color="streamMode === 'stream' ? 'blue' : 'orange'">
            {{
              $t(
                streamMode === 'stream'
                  ? 'task-center.executions.liveStream'
                  : 'task-center.executions.pollingFallback',
              )
            }}
          </a-tag>
          <a-tag v-if="terminal" color="default">{{ $t('task-center.executions.logEnded') }}</a-tag>
          <a-button :loading="loading" size="small" @click="loadSnapshot">
            {{ $t('task-center.common.refresh') }}
          </a-button>
        </a-space>
      </div>
      <div ref="logContainer" class="log-viewer mt-2">
        <template v-if="logs.length">
          <div v-for="item in logs" :key="executionLogKey(item)" class="log-line">
            <span class="log-time">{{ item.loggedAt }}</span>
            <span class="log-shard">[{{ item.shardIndex }}:{{ item.attemptNo }}]</span>
            <span :class="`log-${item.level}`">{{ item.content }}</span>
          </div>
        </template>
        <a-empty v-else :description="$t('task-center.executions.waitingLogs')" />
      </div>
    </template>
    <a-empty v-else :description="$t('task-center.common.empty')" />
    <a-modal
      v-model:open="shardResultOpen"
      :footer="null"
      :title="`${$t('task-center.executions.shardResult')} #${shardResult?.shardIndex ?? ''}`"
      width="min(800px, 94vw)"
    >
      <a-spin :spinning="shardResultLoading">
        <pre v-if="formattedShardResult" class="shard-result m-0 whitespace-pre-wrap break-all">{{
          formattedShardResult
        }}</pre>
        <a-empty v-else-if="!shardResultLoading" :description="$t('task-center.common.empty')" />
      </a-spin>
    </a-modal>
  </a-drawer>
</template>

<style scoped>
.shard-result {
  max-height: 60vh;
  overflow: auto;
}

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
