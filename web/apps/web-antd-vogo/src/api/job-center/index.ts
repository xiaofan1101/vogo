import type { AuditInfo } from '#/api/core/audit';
import type { LargeListQuery, ListOrder } from '#/api/core/list';
import type { CreatePayload, UpdatePayload } from '#/api/core/write';
import type { ListRequestOptions } from '#/api/request';

import { requestClient } from '#/api/request';
import { readSessionEvents } from '#/api/session-stream';

export type AlertChannel = 'bot' | 'email' | 'inbox' | 'webhook';
export type AlertDeliveryStatus = 'cancelled' | 'failed' | 'queued' | 'sending' | 'sent';
export type BlockStrategy = 'cover_early' | 'discard_later' | 'inherit' | 'serial';
export type ExecutionStatus =
  | 'cancelled'
  | 'cancelling'
  | 'dispatching'
  | 'failed'
  | 'queued'
  | 'running'
  | 'skipped'
  | 'succeeded'
  | 'timed_out';
/** 任务类型：http 由 Agent 替 Server 发请求；python、go 只能启动编进 Agent 程序的内置脚本。 */
export type HandlerType = 'go' | 'http' | 'python';
export type ScriptParamType = 'boolean' | 'integer' | 'number' | 'string';
export type JobStatus = 'disabled' | 'enabled';
export type MisfirePolicy = 'catch_up' | 'fire_once' | 'ignore';
export type RouteStrategy =
  | 'busyover'
  | 'consistent_hash'
  | 'failover'
  | 'first'
  | 'inherit'
  | 'last'
  | 'lfu'
  | 'lru'
  | 'random'
  | 'round_robin'
  | 'sharding_broadcast';
export type ScheduleType = 'cron' | 'fixed_delay' | 'fixed_interval' | 'none';
export type ExecutionTriggerType =
  | 'api'
  | 'cron'
  | 'fixed_delay'
  | 'fixed_interval'
  | 'manual'
  | 'parent'
  | 'retry';

export namespace JobCenterApi {
  export interface PageParams {
    page?: number;
    pageSize?: number;
  }

  export interface PageResult<T> {
    items: T[];
    total: number;
    /** 执行记录等大表列表：总数超过 10000 条时为 true，total 停在 10000。 */
    totalCapped?: boolean;
  }

  export interface IdResult {
    id: string;
  }

  export interface OverviewResult {
    todayFrom: string;
    todayTo: string;
    queuedExecutionCount: number;
    todayTimedOutCount: number;
    trend: { from: string; to: string; total: number; abnormal: number }[];
    failureRanking: { jobId: string; jobName: string; failures: number }[];
    agentCount: number;
    enabledJobCount: number;
    jobCount: number;
    onlineAgentCount: number;
    runningExecutionCount: number;
    todayExecutionCount: number;
    todayFailedCount: number;
    todaySuccessCount: number;
  }

  export interface TaskEnvironmentOption {
    code: string;
    id: string;
    isDefault: boolean;
    name: string;
  }

  export interface TaskAgentConfiguration extends AuditInfo {
    blockStrategy: Exclude<BlockStrategy, 'inherit'>;
    environmentCode: string;
    environmentId: string;
    environmentName: string;
    id: string;
    maxConcurrency: number;
    revision: string;
    routeStrategy: Exclude<RouteStrategy, 'inherit'>;
    settings: Record<string, unknown>;
    status: JobStatus;
  }

  export interface TaskAgentConfigurationListParams extends PageParams {
    filters?: string;
    environmentId?: string;
    status?: JobStatus;
  }

  export interface TaskAgentConfigurationSaveParams {
    blockStrategy: TaskAgentConfiguration['blockStrategy'];
    id: string;
    maxConcurrency: number;
    routeStrategy: TaskAgentConfiguration['routeStrategy'];
    settings: Record<string, unknown>;
  }

  /** 内置脚本说明里的一个参数。 */
  export interface ScriptParam {
    description: string;
    enum: null | string[];
    max: null | number;
    maxLength: number;
    min: null | number;
    name: string;
    pattern: string;
    required: boolean;
    type: ScriptParamType;
  }

  /** 运行环境里 Agent 报上来的一个内置脚本。 */
  export interface Script {
    agentCount: number;
    description: string;
    digest: string;
    name: string;
    params: ScriptParam[];
    timeoutSeconds: number;
    type: Exclude<HandlerType, 'http'>;
  }

  /** 勾选了加密的参数（脚本参数名或 HTTP 请求头名）；不带 value 表示沿用已保存的值。 */
  export interface SecretParam {
    name: string;
    value?: string;
  }

  export interface JobDependency {
    condition: 'completed' | 'failure' | 'success';
    jobId: string;
  }

  export interface Job extends AuditInfo {
    apiTriggerEnabled: boolean;
    blockStrategy: BlockStrategy;
    code: string;
    cronExpression: string;
    environmentId: string;
    environmentName: string;
    handlerType: HandlerType;
    id: string;
    intervalSeconds: number;
    lastTriggeredAt: string;
    scheduleIssue?: '' | 'deferred' | 'error' | 'misfire' | 'quota' | 'unavailable';
    scheduleIssueAt?: string;
    lastExecutionStatus: '' | ExecutionStatus;
    lastSuccessAt: string;
    name: string;
    nextTriggerAt: string;
    routeStrategy: RouteStrategy;
    triggerType: ScheduleType;
    status: JobStatus;
    timezone: string;
  }

  export interface JobListParams extends ListOrder, PageParams {
    filters?: string;
    environmentId?: string;
    keyword?: string;
    status?: JobStatus;
    triggerType?: ScheduleType;
  }

  export interface JobOption {
    code: string;
    id: string;
    name: string;
  }

  export interface JobSaveParams {
    agentSelector: Record<string, string>;
    apiTriggerEnabled: boolean;
    blockStrategy: BlockStrategy;
    code: string;
    cronExpression?: string;
    dependencies: JobDependency[];
    deptId?: string;
    description?: string;
    enabled: boolean;
    environmentId: string;
    handlerParams: Record<string, unknown>;
    handlerType: HandlerType;
    id?: string;
    intervalSeconds?: number;
    maxConcurrency: number;
    misfirePolicy: MisfirePolicy;
    name: string;
    retryCount: number;
    retryIntervalSeconds: number;
    routeStrategy: RouteStrategy;
    secretParams: SecretParam[];
    triggerType: ScheduleType;
    shardCount: number;
    timeoutSeconds: number;
    timezone: string;
  }

  export interface JobDetail extends Omit<JobSaveParams, 'enabled' | 'id' | 'secretParams'> {
    createdAt: string;
    id: string;
    /** 已保存值的加密参数名；值不返回。 */
    secretParams: string[];
    status: JobStatus;
    updatedAt: string;
  }

  export interface MatchAgentsParams {
    environmentId: string;
    handlerType: HandlerType;
    agentSelector: Record<string, string>;
    script?: string;
    paramNames?: string[];
  }

  export interface TriggerResult {
    reused: boolean;
    executionId: string;
  }

  export interface Execution {
    createdAt: string;
    parentExecutionId?: string;
    queuedMs: number;
    canRetry: boolean;
    durationMs: number;
    error: string;
    failedShards: number;
    finishedAt: string;
    handlerType: HandlerType;
    id: string;
    jobCode: string;
    jobId: string;
    jobName: string;
    progress: number;
    scheduledAt: string;
    startedAt: string;
    status: ExecutionStatus;
    successShards: number;
    totalShards: number;
    triggerType: ExecutionTriggerType;
  }

  export interface ExecutionListParams extends LargeListQuery, PageParams {
    createdFrom?: string;
    createdTo?: string;
    executionId?: string;
    jobId?: string;
    startedFrom?: string;
    startedTo?: string;
    status?: 'abnormal' | 'active' | ExecutionStatus;
    triggerType?: ExecutionTriggerType;
  }

  export interface ExecutionShard {
    agentId: string;
    agentName: string;
    /** 该分片的尝试总数；详情只带最近几次尝试，全部尝试按分片分页读取。 */
    attemptCount: number;
    currentAttempt: number;
    error: string;
    executionId: string;
    finishedAt: string;
    id: string;
    shardIndex: number;
    shardTotal: number;
    startedAt: string;
    status: ExecutionStatus;
  }

  export interface ExecutionAttempt {
    agentId: string;
    attemptNo: number;
    dispatchedAt: string;
    durationMs: number;
    error: string;
    executionId: string;
    finishedAt: string;
    id: string;
    shardId: string;
    startedAt: string;
    status: ExecutionStatus;
  }

  export interface ExecutionShardResult {
    result: Record<string, unknown>;
    shardId: string;
    shardIndex: number;
    status: ExecutionStatus;
  }

  export interface ExecutionDetail extends Execution {
    /** 每个分片最近几次尝试。 */
    attempts: ExecutionAttempt[];
    result: Record<string, unknown>;
    shards: ExecutionShard[];
  }

  export interface ExecutionLog {
    attemptNo: number;
    content: string;
    level: string;
    loggedAt: string;
    seq: string;
    shardIndex: number;
    stream: string;
  }

  export interface ExecutionLogResult {
    hasMore: boolean;
    items: ExecutionLog[];
    nextCursor: string;
    terminal: boolean;
  }

  export interface AlertRule extends AuditInfo {
    channel: AlertChannel;
    cooldownSeconds: number;
    eventTypes: string[];
    id: string;
    jobId: string;
    jobName: string;
    name: string;
    receivers: string[];
    /** 机器人渠道选的告警机器人和另外私信的后台账号。 */
    botIds: string[];
    botUserIds: string[];
    status: JobStatus;
  }

  export interface AlertRuleSaveParams {
    channel: AlertChannel;
    cooldownSeconds: number;
    enabled: boolean;
    eventTypes: string[];
    id?: string;
    jobId?: string;
    name: string;
    receivers: string[];
    botIds: string[];
    botUserIds: string[];
  }

  export interface AlertEvent {
    channel: AlertChannel;
    createdAt: string;
    errorMessage: string;
    eventType: 'failed' | 'timed_out';
    executionId: string;
    id: string;
    jobCode: string;
    jobId: string;
    jobName: string;
    receiver: string;
    retryCount: number;
    ruleId: string;
    ruleName: string;
    scheduledAt: string;
    sentAt: string;
    status: AlertDeliveryStatus;
  }

  /** 分给一个 Task Agent 节点、还没有结束的一次执行尝试。 */
  export interface NodeRunningItem {
    durationMs: number;
    executionId: string;
    handlerType: string;
    id: string;
    jobName: string;
    shardIndex: number;
    /** 开始执行的时间，还没开始时是分发时间。 */
    startedAt: string;
    status: ExecutionStatus;
  }

  export interface NodeRunningParams extends PageParams {
    /** 任务名称或执行 ID。 */
    keyword?: string;
    nodeId: string;
    status?: 'cancelling' | 'dispatching' | 'running';
  }

  export interface NodeRunning {
    /** 数据范围外的数量，不受筛选影响。 */
    hidden: number;
    /** 先开始的在前。 */
    items: NodeRunningItem[];
    total: number;
  }

  export interface AlertEventListParams extends LargeListQuery, PageParams {
    channel?: AlertChannel;
    executionId?: string;
    jobId?: string;
    ruleId?: string;
    status?: AlertDeliveryStatus;
  }
}

const endpoints = {
  agentConfigurations: '/admin/job-center/agent-configurations',
  agentConfigurationsUpdate: '/admin/job-center/agent-configurations/update',
  alertRules: '/admin/job-center/alert-rules',
  alertRulesDelete: '/admin/job-center/alert-rules/delete',
  alertRulesCreate: '/admin/job-center/alert-rules/create',
  alertRulesUpdate: '/admin/job-center/alert-rules/update',
  alertRulesStatus: '/admin/job-center/alert-rules/status',
  alertEvents: '/admin/job-center/alert-events',
  alertEventsRetry: '/admin/job-center/alert-events/retry',
  alertEventsCancel: '/admin/job-center/alert-events/cancel',
  executionCancel: '/admin/job-center/executions/cancel',
  executionDetail: '/admin/job-center/executions/detail',
  executionRunning: '/admin/job-center/executions/running',
  executionLogs: '/admin/job-center/executions/logs',
  executionLogStream: '/admin/job-center/executions/logs/stream',
  executionRetry: '/admin/job-center/executions/retry',
  executionShardAttempts: '/admin/job-center/executions/shard-attempts',
  executionShardResult: '/admin/job-center/executions/shard-result',
  executions: '/admin/job-center/executions',
  jobDelete: '/admin/job-center/jobs/delete',
  jobDetail: '/admin/job-center/jobs/detail',
  jobs: '/admin/job-center/jobs',
  jobOptions: '/admin/job-center/jobs/options',
  jobCreate: '/admin/job-center/jobs/create',
  jobUpdate: '/admin/job-center/jobs/update',
  jobStatus: '/admin/job-center/jobs/status',
  jobTrigger: '/admin/job-center/jobs/trigger',
  jobPreviewCron: '/admin/job-center/jobs/preview-cron',
  jobMatchAgents: '/admin/job-center/jobs/match-agents',
  overview: '/admin/job-center/overview',
  taskEnvironmentOptions: '/admin/job-center/environments/options',
  taskEnvironmentScripts: '/admin/job-center/environments/scripts',
} as const;

export async function previewJobCronApi(cronExpression: string, timezone: string) {
  return requestClient.get<{ times: string[] }>(endpoints.jobPreviewCron, {
    params: { cronExpression, timezone },
  });
}

export async function matchJobAgentsApi(params: JobCenterApi.MatchAgentsParams) {
  return requestClient.post<{ matched: number }>(endpoints.jobMatchAgents, params);
}

export async function getJobCenterOverviewApi() {
  return requestClient.get<JobCenterApi.OverviewResult>(endpoints.overview);
}

export async function getTaskEnvironmentOptionsApi() {
  return requestClient.get<{ items: JobCenterApi.TaskEnvironmentOption[] }>(
    endpoints.taskEnvironmentOptions,
  );
}

/** 运行环境里可用的内置脚本，编辑 Python、Go 任务时选择。 */
export async function getTaskEnvironmentScriptsApi(environmentId: string) {
  return requestClient.get<{ items: JobCenterApi.Script[] }>(endpoints.taskEnvironmentScripts, {
    params: { environmentId },
  });
}

export async function getTaskAgentConfigurationsApi(
  params: JobCenterApi.TaskAgentConfigurationListParams = {},
) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.TaskAgentConfiguration>>(
    endpoints.agentConfigurations,
    { params },
  );
}

export async function updateTaskAgentConfigurationApi(
  data: JobCenterApi.TaskAgentConfigurationSaveParams,
) {
  return requestClient.post(endpoints.agentConfigurationsUpdate, data);
}

export async function getJobsApi(params: JobCenterApi.JobListParams) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.Job>>(endpoints.jobs, { params });
}

export async function getJobOptionsApi() {
  return requestClient.get<{ items: JobCenterApi.JobOption[] }>(endpoints.jobOptions);
}

export async function createJobApi(data: CreatePayload<JobCenterApi.JobSaveParams>) {
  return requestClient.post(endpoints.jobCreate, data);
}

export async function updateJobApi(data: UpdatePayload<JobCenterApi.JobSaveParams>) {
  return requestClient.post(endpoints.jobUpdate, data);
}

export async function getJobDetailApi(id: string) {
  return requestClient.get<JobCenterApi.JobDetail>(endpoints.jobDetail, { params: { id } });
}

export async function deleteJobApi(ids: string[]) {
  return requestClient.post(endpoints.jobDelete, { ids });
}

export async function setJobStatusApi(ids: string[], enabled: boolean) {
  return requestClient.post(endpoints.jobStatus, { enabled, ids });
}

export async function setTaskAgentConfigurationStatusApi(ids: string[], enabled: boolean) {
  return requestClient.post('/admin/job-center/agent-configurations/status', { enabled, ids });
}

export async function triggerJobApi(
  id: string,
  requestId: string,
  params?: Record<string, unknown>,
) {
  return requestClient.post<JobCenterApi.TriggerResult>(endpoints.jobTrigger, {
    id,
    params,
    requestId,
  });
}

export async function getExecutionsApi(
  params: JobCenterApi.ExecutionListParams,
  options?: ListRequestOptions,
) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.Execution>>(endpoints.executions, {
    params,
    ...options,
  });
}

export async function getExecutionDetailApi(id: string) {
  return requestClient.get<JobCenterApi.ExecutionDetail>(endpoints.executionDetail, {
    params: { id },
  });
}

/** 执行详情每个分片只带最近几次尝试，全部尝试按分片分页读取，按尝试序号升序。 */
export async function getExecutionShardAttemptsApi(
  executionId: string,
  shardId: string,
  params: JobCenterApi.PageParams,
) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.ExecutionAttempt>>(
    endpoints.executionShardAttempts,
    { params: { ...params, executionId, shardId } },
  );
}

/** 执行汇总只保留各分片的截断摘要，完整输出按分片读取。 */
/** 分给一个 Task Agent 节点、还没有结束的任务。 */
export async function getNodeRunningExecutionsApi(params: JobCenterApi.NodeRunningParams) {
  return requestClient.get<JobCenterApi.NodeRunning>(endpoints.executionRunning, { params });
}

export async function getExecutionShardResultApi(executionId: string, shardId: string) {
  return requestClient.get<JobCenterApi.ExecutionShardResult>(endpoints.executionShardResult, {
    params: { executionId, shardId },
  });
}

export async function cancelExecutionApi(id: string, reason?: string) {
  return requestClient.post(endpoints.executionCancel, { id, reason });
}

export async function retryExecutionApi(id: string, reason?: string) {
  return requestClient.post<JobCenterApi.TriggerResult>(endpoints.executionRetry, { id, reason });
}

export async function getExecutionLogsApi(executionId: string, cursor?: string) {
  return requestClient.get<JobCenterApi.ExecutionLogResult>(endpoints.executionLogs, {
    params: { cursor, executionId, limit: 200 },
  });
}

export async function subscribeExecutionLogsApi(
  executionId: string,
  onSnapshot: () => void,
  signal: AbortSignal,
) {
  const query = new URLSearchParams({ executionId });
  await readSessionEvents(
    `${endpoints.executionLogStream}?${query}`,
    signal,
    (status) => new Error(`Execution log stream failed with status ${status}`),
    (event) => {
      if (event.includes('event: snapshot')) onSnapshot();
    },
  );
  if (!signal.aborted) throw new Error('Execution log stream closed unexpectedly');
}

export async function getAlertRulesApi(params: JobCenterApi.PageParams = {}) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.AlertRule>>(endpoints.alertRules, {
    params,
  });
}

export async function createAlertRuleApi(data: CreatePayload<JobCenterApi.AlertRuleSaveParams>) {
  return requestClient.post(endpoints.alertRulesCreate, data);
}

export async function updateAlertRuleApi(data: UpdatePayload<JobCenterApi.AlertRuleSaveParams>) {
  return requestClient.post(endpoints.alertRulesUpdate, data);
}

export async function deleteAlertRuleApi(ids: string[]) {
  return requestClient.post(endpoints.alertRulesDelete, { ids });
}

export async function setAlertRuleStatusApi(ids: string[], enabled: boolean) {
  return requestClient.post(endpoints.alertRulesStatus, { enabled, ids });
}

export async function getAlertEventsApi(
  params: JobCenterApi.AlertEventListParams = {},
  options?: ListRequestOptions,
) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.AlertEvent>>(
    endpoints.alertEvents,
    { params, ...options },
  );
}

export async function retryAlertEventApi(ids: string[]) {
  return requestClient.post(endpoints.alertEventsRetry, { ids });
}

export async function cancelAlertEventApi(ids: string[], pendingOnly = false) {
  return requestClient.post(endpoints.alertEventsCancel, { ids, pendingOnly });
}
