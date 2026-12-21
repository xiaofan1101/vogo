<script lang="ts" setup>
import type { JobCenterApi } from '#/api/job-center';

import { computed, nextTick, onUnmounted, reactive, ref, watch } from 'vue';

import { formatDateTime } from '@vben/utils';

import {
  getExecutionDetailApi,
  getExecutionLogsApi,
  getExecutionShardAttemptsApi,
  getExecutionShardResultApi,
  subscribeExecutionLogsApi,
} from '#/api/job-center';
import { $t } from '#/locales';

import { formatDuration, statusColor, statusText } from '../shared';

defineOptions({ name: 'TaskExecutionDetailDrawer' });

const props = defineProps<{ execution?: JobCenterApi.Execution }>();
const emit = defineEmits<{ openExecution: [id: string] }>();
const open = defineModel<boolean>('open', { default: false });

// 详情和日志刷新的最小间隔。多个 Agent 并行写日志时推送很密，逐条刷新会很快耗尽账号的读请求额度；
// 间隔内到达的推送合并成间隔结束后的一次刷新。
const SNAPSHOT_MIN_INTERVAL_MS = 1000;
// 推送不可用时的轮询间隔。
const POLLING_INTERVAL_MS = 2000;
// 一次刷新最多连续读取的日志页数（服务端每页最多 1 MiB）；还有剩余时显示“继续加载”，不把整个执行的日志一次读进浏览器。
const MAX_LOG_PAGES_PER_REFRESH = 5;
// 抽屉中最多保留的日志字符数，超出后丢弃最早的日志行并提示。
const MAX_RETAINED_LOG_CHARS = 4 * 1024 * 1024;
// 执行详情每个分片返回的最近尝试数，与服务端 executionDetailAttemptsPerShard 一致；更早的尝试按分片分页读取。
const DETAIL_ATTEMPTS_PER_SHARD = 3;
// 分片全部尝试每页条数（服务端每页最多 200 条）。
const SHARD_ATTEMPTS_PAGE_SIZE = 10;

const logs = ref<JobCenterApi.ExecutionLog[]>([]);
const keyword = ref('');
const errorsOnly = ref(false);
const followLogs = ref(true);
const selectedShard = ref<number>();
const filteredLogs = computed(() => {
  const text = keyword.value.trim().toLowerCase();
  if (!text && selectedShard.value === undefined && !errorsOnly.value) return logs.value;
  return logs.value.filter(
    (log) =>
      (selectedShard.value === undefined || log.shardIndex === selectedShard.value) &&
      (!errorsOnly.value || log.level === 'error' || log.stream === 'stderr') &&
      (!text || log.content.toLowerCase().includes(text)),
  );
});
watch(followLogs, (enabled) => {
  if (enabled) void scrollToBottom();
});
const detail = ref<JobCenterApi.ExecutionDetail>();
const cursor = ref<string>();
const loading = ref(false);
const terminal = ref(false);
const logsHasMore = ref(false);
const logsTrimmed = ref(false);
const streamMode = ref<'polling' | 'stream'>('stream');
const detailFailed = ref(false);
const logsFailed = ref(false);
const failedResult = ref<string>();
const failedAttempts = ref<{ shardId: string; page: number; pageSize: number }>();
const logContainer = ref<HTMLElement>();
let timer: ReturnType<typeof setInterval> | undefined;
let streamAbort: AbortController | undefined;
let retainedLogChars = 0;
// 每次打开或切换执行递增；旧会话的响应和已排期的刷新都不再生效。
let snapshotSession = 0;
let snapshotInFlight = false;
type SnapshotPart = 'all' | 'detail' | 'logs';
let queuedPart: SnapshotPart | undefined;
let snapshotTimer: ReturnType<typeof setTimeout> | undefined;
let lastSnapshotAt = 0;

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
  failedResult.value = undefined;
  shardResult.value = undefined;
  shardResultOpen.value = true;
  shardResultLoading.value = true;
  try {
    const result = await getExecutionShardResultApi(executionId, shardId);
    if (isCurrentRequest() && shardResultOpen.value && props.execution?.id === executionId) {
      shardResult.value = result;
    }
  } catch {
    if (isCurrentRequest() && shardResultOpen.value) failedResult.value = shardId;
  } finally {
    if (isCurrentRequest()) shardResultLoading.value = false;
  }
}

const attemptColumns = computed(() => [
  { dataIndex: 'attemptNo', title: '#', width: 65 },
  { dataIndex: 'agentId', title: 'Agent', width: 220 },
  { dataIndex: 'durationMs', title: $t('task-center.executions.duration'), width: 110 },
  { dataIndex: 'error', title: $t('task-center.executions.error'), width: 280 },
  { dataIndex: 'status', title: $t('task-center.common.status'), width: 110 },
]);
const shardIndexById = computed(
  () => new Map((detail.value?.shards ?? []).map((shard) => [shard.id, shard.shardIndex])),
);

const shardAttemptsOpen = ref(false);
const shardAttemptsLoading = ref(false);
const shardAttemptsTarget = ref<{ id: string; shardIndex: number }>();
const shardAttempts = ref<JobCenterApi.ExecutionAttempt[]>([]);
const shardAttemptsPagination = reactive({
  current: 1,
  pageSize: SHARD_ATTEMPTS_PAGE_SIZE,
  total: 0,
});

// 每次读取分片尝试递增序号；切换分片、翻页或关闭后，先发后到的旧响应不再生效。
let shardAttemptsRequestSeq = 0;

async function loadShardAttempts(
  shardId: string,
  page: number,
  pageSize = shardAttemptsPagination.pageSize,
) {
  const executionId = props.execution?.id;
  if (!executionId) return;
  const requestSeq = ++shardAttemptsRequestSeq;
  const isCurrentRequest = () => requestSeq === shardAttemptsRequestSeq;
  failedAttempts.value = undefined;
  shardAttemptsLoading.value = true;
  try {
    const result = await getExecutionShardAttemptsApi(executionId, shardId, {
      page,
      pageSize,
    });
    if (isCurrentRequest() && shardAttemptsOpen.value && props.execution?.id === executionId) {
      shardAttempts.value = result.items;
      shardAttemptsPagination.current = page;
      shardAttemptsPagination.pageSize = pageSize;
      shardAttemptsPagination.total = result.total;
    }
  } catch {
    if (isCurrentRequest()) failedAttempts.value = { shardId, page, pageSize };
  } finally {
    if (isCurrentRequest()) shardAttemptsLoading.value = false;
  }
}

// 详情每个分片只带最近几次尝试，全部尝试打开后按分片分页读取，不随详情每秒刷新。
function openShardAttempts(shardId: string, shardIndex: number) {
  shardAttemptsTarget.value = { id: shardId, shardIndex };
  shardAttempts.value = [];
  shardAttemptsPagination.current = 1;
  shardAttemptsPagination.total = 0;
  shardAttemptsOpen.value = true;
  void loadShardAttempts(shardId, 1);
}

function changeShardAttemptsPage(page: { current?: number; pageSize?: number }) {
  if (shardAttemptsTarget.value)
    void loadShardAttempts(shardAttemptsTarget.value.id, page.current ?? 1, page.pageSize);
}

function closeShardAttempts() {
  shardAttemptsRequestSeq += 1;
  shardAttemptsOpen.value = false;
  shardAttemptsLoading.value = false;
  shardAttemptsTarget.value = undefined;
  shardAttempts.value = [];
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

function resetSnapshotScheduler() {
  snapshotSession += 1;
  snapshotInFlight = false;
  queuedPart = undefined;
  lastSnapshotAt = 0;
  if (snapshotTimer) {
    clearTimeout(snapshotTimer);
    snapshotTimer = undefined;
  }
}

async function scrollToBottom() {
  await nextTick();
  if (followLogs.value && logContainer.value)
    logContainer.value.scrollTop = logContainer.value.scrollHeight;
}

function appendLogs(items: JobCenterApi.ExecutionLog[]) {
  if (items.length === 0) return;
  const combined = [...logs.value, ...items];
  retainedLogChars += items.reduce((total, item) => total + item.content.length, 0);
  let dropped = 0;
  while (retainedLogChars > MAX_RETAINED_LOG_CHARS && dropped < combined.length - 1) {
    retainedLogChars -= combined[dropped]?.content.length ?? 0;
    dropped += 1;
  }
  if (dropped > 0) logsTrimmed.value = true;
  logs.value = dropped > 0 ? combined.slice(dropped) : combined;
}

// 日志按游标增量读取：每次只取上次之后的新日志，一次刷新最多读 MAX_LOG_PAGES_PER_REFRESH 页。
async function loadLogs(executionId: string, session: number) {
  loading.value = true;
  logsFailed.value = false;
  try {
    for (let page = 0; page < MAX_LOG_PAGES_PER_REFRESH; page += 1) {
      const result = await getExecutionLogsApi(executionId, cursor.value);
      if (session !== snapshotSession) return;
      appendLogs(result.items);
      cursor.value = result.nextCursor || cursor.value;
      logsHasMore.value = result.hasMore;
      terminal.value = result.terminal && !result.hasMore;
      if (!result.hasMore) break;
    }
    await scrollToBottom();
  } catch {
    if (session === snapshotSession) logsFailed.value = true;
  } finally {
    if (session === snapshotSession) loading.value = false;
  }
}

async function loadDetail(executionId: string, session: number) {
  detailFailed.value = false;
  try {
    const result = await getExecutionDetailApi(executionId);
    if (session === snapshotSession && open.value && props.execution?.id === executionId) {
      detail.value = result;
    }
  } catch {
    if (session === snapshotSession) detailFailed.value = true;
  }
}

async function runSnapshot() {
  const executionId = props.execution?.id;
  if (!open.value || !executionId) return;
  const session = snapshotSession;
  snapshotInFlight = true;
  const part = queuedPart;
  queuedPart = undefined;
  lastSnapshotAt = Date.now();
  try {
    await Promise.all([
      part !== 'logs' && loadDetail(executionId, session),
      part !== 'detail' && loadLogs(executionId, session),
    ]);
  } finally {
    if (session === snapshotSession) {
      snapshotInFlight = false;
      if (queuedPart) scheduleSnapshot(queuedPart);
    }
  }
}

function requestSnapshot() {
  scheduleSnapshot('all');
}

// 分区重试共用推送的限流与会话保护。等待期间来了另一分区的刷新才合并成完整快照。
function scheduleSnapshot(part: SnapshotPart) {
  if (!open.value || !props.execution?.id) return;
  queuedPart = queuedPart && queuedPart !== part ? 'all' : part;
  if (snapshotInFlight || snapshotTimer) return;
  const wait = lastSnapshotAt + SNAPSHOT_MIN_INTERVAL_MS - Date.now();
  if (wait > 0) {
    snapshotTimer = setTimeout(() => {
      snapshotTimer = undefined;
      void runSnapshot();
    }, wait);
    return;
  }
  void runSnapshot();
}

function startPollingFallback() {
  streamMode.value = 'polling';
  if (!timer) timer = setInterval(requestSnapshot, POLLING_INTERVAL_MS);
}

function startStreaming() {
  stopPolling();
  streamMode.value = 'stream';
  requestSnapshot();
  const executionId = props.execution?.id;
  if (!executionId) return;
  const controller = new AbortController();
  streamAbort = controller;
  void subscribeExecutionLogsApi(executionId, requestSnapshot, controller.signal).catch(
    (error: unknown) => {
      if (error instanceof DOMException && error.name === 'AbortError') return;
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
    resetSnapshotScheduler();
    closeShardAttempts();
    logs.value = [];
    errorsOnly.value = false;
    keyword.value = '';
    selectedShard.value = undefined;
    followLogs.value = true;
    retainedLogChars = 0;
    detail.value = undefined;
    cursor.value = undefined;
    loading.value = false;
    terminal.value = false;
    logsHasMore.value = false;
    logsTrimmed.value = false;
    streamMode.value = 'stream';
    detailFailed.value = false;
    logsFailed.value = false;
    shardResultRequestSeq++;
    shardResultOpen.value = false;
    failedResult.value = undefined;
    failedAttempts.value = undefined;
    if (isOpen && props.execution?.id) {
      startStreaming();
    }
  },
);

onUnmounted(() => {
  stopPolling();
  resetSnapshotScheduler();
});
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
        <a-descriptions-item :label="$t('task-center.alertEvents.execution')">
          <a-typography-text :copyable="{ text: execution.id }" class="break-all">{{
            execution.id
          }}</a-typography-text>
        </a-descriptions-item>
        <a-descriptions-item :label="$t('task-center.executions.queuedMs')">
          {{ formatDuration(execution.queuedMs) }}
        </a-descriptions-item>
        <a-descriptions-item
          v-if="execution.triggerType === 'retry' && execution.parentExecutionId"
          :label="$t('task-center.executions.retryOf')"
          :span="2"
        >
          <a-button
            class="!px-0"
            type="link"
            @click="emit('openExecution', execution.parentExecutionId)"
            >{{ execution.parentExecutionId }}</a-button
          >
        </a-descriptions-item>
        <a-descriptions-item :label="$t('task-center.executions.startedAt')">
          {{ formatDateTime(execution.startedAt) || '-' }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('task-center.executions.duration')">
          {{ execution.startedAt ? formatDuration(execution.durationMs) : '—' }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('task-center.executions.progress')">
          {{ Number.isFinite(execution.progress) ? `${execution.progress}%` : '—' }}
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

      <a-alert
        v-if="detailFailed"
        class="my-3"
        :message="$t('task-center.executions.detailFailed')"
        show-icon
        type="error"
      >
        <template #action
          ><a-button size="small" @click="scheduleSnapshot('detail')">{{
            $t('common.refresh')
          }}</a-button></template
        >
      </a-alert>
      <a-collapse v-if="detail" class="mt-4" ghost>
        <a-collapse-panel key="result" :header="$t('task-center.executions.result')">
          <pre v-if="formattedResult" class="m-0 whitespace-pre-wrap break-all" dir="ltr">{{
            formattedResult
          }}</pre>
          <span v-else>-</span>
        </a-collapse-panel>
        <a-collapse-panel key="shards" :header="$t('task-center.executions.shards')">
          <a-table
            :scroll="{ x: 'max-content' }"
            :columns="[
              { dataIndex: 'shardIndex', title: '#', width: 65 },
              { dataIndex: 'agentName', ellipsis: true, title: 'Agent', width: 160 },
              {
                dataIndex: 'currentAttempt',
                title: $t('task-center.executions.attempt'),
                width: 130,
              },
              { key: 'attempts', title: $t('task-center.executions.attempts'), width: 130 },
              {
                dataIndex: 'error',
                ellipsis: true,
                title: $t('task-center.executions.error'),
                width: 260,
              },
              { key: 'shardResult', title: $t('task-center.executions.shardResult'), width: 130 },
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
              <template v-else-if="column.key === 'attempts'">
                <a-button
                  size="small"
                  type="link"
                  @click="openShardAttempts(record.id, record.shardIndex)"
                >
                  {{ $t('task-center.executions.viewAllAttempts', { count: record.attemptCount }) }}
                </a-button>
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
          <a-alert
            class="mb-2"
            :message="
              $t('task-center.executions.recentAttemptsHint', { count: DETAIL_ATTEMPTS_PER_SHARD })
            "
            show-icon
            type="info"
          />
          <a-table
            :scroll="{ x: 'max-content' }"
            :columns="[
              { key: 'shard', title: $t('task-center.executions.shard'), width: 80 },
              ...attemptColumns,
            ]"
            :data-source="detail.attempts"
            :pagination="false"
            row-key="id"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'shard'">
                {{ shardIndexById.get(record.shardId) ?? '-' }}
              </template>
              <template v-else-if="column.dataIndex === 'status'">
                <a-tag :color="statusColor(record.status)">{{ statusText(record.status) }}</a-tag>
              </template>
              <template v-else-if="column.dataIndex === 'durationMs'">
                {{ formatDuration(record.durationMs) }}
              </template>
            </template>
          </a-table>
        </a-collapse-panel>
      </a-collapse>

      <div class="mt-4 flex flex-wrap items-center justify-between gap-2">
        <strong>{{ $t('task-center.executions.logs') }}</strong>
        <a-space wrap>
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
          <a-button v-if="logsHasMore" size="small" @click="scheduleSnapshot('logs')">
            {{ $t('task-center.executions.loadMoreLogs') }}
          </a-button>
          <a-button :loading="loading" size="small" @click="requestSnapshot">
            {{ $t('task-center.common.refresh') }}
          </a-button>
        </a-space>
      </div>
      <a-alert
        v-if="logsFailed"
        class="my-3"
        :message="$t('task-center.executions.logsFailed')"
        show-icon
        type="error"
      >
        <template #action
          ><a-button size="small" @click="scheduleSnapshot('logs')">{{
            $t('common.refresh')
          }}</a-button></template
        >
      </a-alert>
      <a-alert
        v-if="logsTrimmed"
        class="mt-2"
        :message="$t('task-center.executions.logsTrimmed')"
        show-icon
        type="info"
      />
      <a-space class="log-filters mt-3" wrap>
        <a-input
          v-model:value="keyword"
          :placeholder="$t('common.search')"
          allow-clear
          style="width: 190px"
        />
        <a-select
          v-model:value="selectedShard"
          allow-clear
          :placeholder="$t('task-center.executions.shard')"
          :options="detail?.shards.map((s) => ({ label: `#${s.shardIndex}`, value: s.shardIndex }))"
          style="min-width: 115px"
        />
        <a-checkbox v-model:checked="errorsOnly">{{
          $t('task-center.executions.errorsOnly')
        }}</a-checkbox>
        <a-checkbox v-model:checked="followLogs">{{
          $t('task-center.executions.followLogs')
        }}</a-checkbox>
        <span class="text-muted-foreground text-xs"
          >{{ filteredLogs.length }} / {{ logs.length }}</span
        >
      </a-space>
      <div ref="logContainer" class="log-viewer mt-2" dir="ltr">
        <template v-if="filteredLogs.length">
          <div v-for="item in filteredLogs" :key="executionLogKey(item)" class="log-line">
            <span class="log-time">{{ formatDateTime(item.loggedAt) }}</span>
            <span class="log-shard">[{{ item.shardIndex }}:{{ item.attemptNo }}]</span>
            <span :class="`log-${item.level}`">{{ item.content }}</span>
          </div>
        </template>
        <a-empty
          v-else
          :description="
            logs.length || terminal
              ? $t('task-center.common.empty')
              : $t('task-center.executions.waitingLogs')
          "
        />
      </div>
    </template>
    <a-empty v-else :description="$t('task-center.common.empty')" />
    <a-modal
      v-model:open="shardResultOpen"
      :footer="null"
      :title="`${$t('task-center.executions.shardResult')} #${shardResult?.shardIndex ?? ''}`"
      width="min(800px, 94vw)"
    >
      <a-alert
        v-if="failedResult"
        class="my-3"
        :message="$t('task-center.common.loadFailed')"
        show-icon
        type="error"
      >
        <template #action
          ><a-button size="small" @click="openShardResult(failedResult)">{{
            $t('common.refresh')
          }}</a-button></template
        >
      </a-alert>
      <a-spin v-else :spinning="shardResultLoading">
        <pre
          v-if="formattedShardResult"
          class="shard-result m-0 whitespace-pre-wrap break-all"
          dir="ltr"
          >{{ formattedShardResult }}</pre>
        <a-empty v-else-if="!shardResultLoading" :description="$t('task-center.common.empty')" />
      </a-spin>
    </a-modal>
    <a-modal
      :footer="null"
      :open="shardAttemptsOpen"
      :title="`${$t('task-center.executions.shardAttempts')} #${shardAttemptsTarget?.shardIndex ?? ''}`"
      width="min(900px, 94vw)"
      @cancel="closeShardAttempts"
    >
      <a-alert
        v-if="failedAttempts"
        class="my-3"
        :message="$t('task-center.common.loadFailed')"
        show-icon
        type="error"
      >
        <template #action
          ><a-button
            size="small"
            @click="
              loadShardAttempts(
                failedAttempts.shardId,
                failedAttempts.page,
                failedAttempts.pageSize,
              )
            "
            >{{ $t('common.refresh') }}</a-button
          ></template
        >
      </a-alert>
      <a-table
        :columns="attemptColumns"
        :data-source="shardAttempts"
        :loading="shardAttemptsLoading"
        :pagination="{
          current: shardAttemptsPagination.current,
          pageSize: shardAttemptsPagination.pageSize,
          total: shardAttemptsPagination.total,
        }"
        :scroll="{ x: 'max-content' }"
        row-key="id"
        size="small"
        @change="changeShardAttemptsPage"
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
