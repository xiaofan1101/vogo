import { requestClient } from '#/api/request';

export type AlertChannel = 'email' | 'webhook';
export type AlertDeliveryStatus = 'cancelled' | 'failed' | 'queued' | 'sending' | 'sent';
export type AgentStatus = 'disabled' | 'draining' | 'offline' | 'online' | 'pending' | 'revoked';
export type BlockStrategy = 'cover_early' | 'discard_later' | 'inherit' | 'serial';
export type ExecutorGroupBlockStrategy = Exclude<BlockStrategy, 'inherit'>;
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
export type HandlerType = 'command' | 'http' | 'nodejs' | 'php' | 'powershell' | 'python' | 'shell';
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
export type ExecutorGroupRouteStrategy = Exclude<RouteStrategy, 'inherit'>;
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
  }

  export interface IdResult {
    id: string;
  }

  export interface OverviewResult {
    agentCount: number;
    enabledJobCount: number;
    jobCount: number;
    onlineAgentCount: number;
    runningExecutionCount: number;
    todayExecutionCount: number;
    todayFailedCount: number;
    todaySuccessCount: number;
  }

  export interface ExecutorGroup {
    agentCount: number;
    blockStrategy: ExecutorGroupBlockStrategy;
    code: string;
    description: string;
    id: string;
    maxConcurrency: number;
    name: string;
    onlineAgentCount: number;
    routeStrategy: ExecutorGroupRouteStrategy;
    status: JobStatus;
    trustedExecution: boolean;
    updatedAt: string;
  }

  export interface ExecutorGroupSaveParams {
    blockStrategy: ExecutorGroupBlockStrategy;
    code: string;
    description?: string;
    enabled: boolean;
    id?: string;
    maxConcurrency: number;
    name: string;
    routeStrategy: ExecutorGroupRouteStrategy;
    trustedExecution: boolean;
  }

  export interface ExecutorGroupListParams extends PageParams {
    keyword?: string;
    status?: JobStatus;
  }

  export type ExecutorGroupOption = Pick<
    ExecutorGroup,
    'code' | 'id' | 'name' | 'trustedExecution'
  >;

  export interface Agent {
    agentId: string;
    arch: string;
    availableSlots: number;
    groupId: string;
    groupName: string;
    hostname: string;
    id: string;
    ip: string;
    lastSeenAt: string;
    name: string;
    os: string;
    status: AgentStatus;
    totalSlots: number;
    updatedAt: string;
    version: string;
  }

  export interface AgentListParams extends PageParams {
    groupId?: string;
    keyword?: string;
    status?: AgentStatus;
  }

  export interface AgentCredentialResult {
    expiresAt: string;
    id: string;
    token: string;
    tokenId: string;
  }

  export interface AgentCredentialParams {
    agentId?: string;
    groupId?: string;
    id?: string;
    name?: string;
  }

  export interface JobDependency {
    condition: 'completed' | 'failure' | 'success';
    jobId: string;
  }

  export interface Job {
    apiTriggerEnabled: boolean;
    blockStrategy: BlockStrategy;
    code: string;
    cronExpression: string;
    groupId: string;
    groupName: string;
    handlerName: string;
    handlerType: HandlerType;
    id: string;
    intervalSeconds: number;
    lastTriggeredAt: string;
    name: string;
    nextTriggerAt: string;
    routeStrategy: RouteStrategy;
    triggerType: ScheduleType;
    status: JobStatus;
    timezone: string;
    updatedAt: string;
  }

  export interface JobListParams extends PageParams {
    groupId?: string;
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
    apiTriggerEnabled: boolean;
    blockStrategy: BlockStrategy;
    code: string;
    cronExpression?: string;
    dependencies: JobDependency[];
    deptId?: string;
    description?: string;
    enabled: boolean;
    groupId: string;
    handlerName: string;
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
    triggerType: ScheduleType;
    shardCount: number;
    timeoutSeconds: number;
    timezone: string;
  }

  export interface JobDetail extends Omit<JobSaveParams, 'enabled' | 'id'> {
    createdAt: string;
    id: string;
    status: JobStatus;
    updatedAt: string;
  }

  export interface TriggerResult {
    executionId: string;
  }

  export interface ApiCredentialResult {
    createdAt: string;
    token: string;
    tokenId: string;
  }

  export interface Execution {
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

  export interface ExecutionListParams extends PageParams {
    jobId?: string;
    startedFrom?: string;
    startedTo?: string;
    status?: ExecutionStatus;
    triggerType?: ExecutionTriggerType;
  }

  export interface ExecutionShard {
    agentId: string;
    agentName: string;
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

  export interface ExecutionDetail extends Execution {
    attempts: ExecutionAttempt[];
    result: Record<string, unknown>;
    shards: ExecutionShard[];
    triggerParams: Record<string, unknown>;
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

  export interface AlertRule {
    channels: AlertChannel[];
    cooldownSeconds: number;
    eventTypes: string[];
    id: string;
    jobId: string;
    jobName: string;
    name: string;
    receivers: string[];
    status: JobStatus;
    updatedAt: string;
  }

  export interface AlertRuleSaveParams {
    channels: [AlertChannel];
    cooldownSeconds: number;
    enabled: boolean;
    eventTypes: string[];
    id?: string;
    jobId?: string;
    name: string;
    receivers: string[];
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

  export interface AlertEventListParams extends PageParams {
    channel?: AlertChannel;
    executionId?: string;
    jobId?: string;
    ruleId?: string;
    status?: AlertDeliveryStatus;
  }
}

const endpoints = {
  agentCredential: '/admin/job-center/agents/credential',
  agentDelete: '/admin/job-center/agents/delete',
  agentDrain: '/admin/job-center/agents/drain',
  agents: '/admin/job-center/agents',
  agentStatus: '/admin/job-center/agents/status',
  alertRules: '/admin/job-center/alert-rules',
  alertRulesDelete: '/admin/job-center/alert-rules/delete',
  alertRulesSave: '/admin/job-center/alert-rules/save',
  alertRulesStatus: '/admin/job-center/alert-rules/status',
  alertEvents: '/admin/job-center/alert-events',
  alertEventsRetry: '/admin/job-center/alert-events/retry',
  executionCancel: '/admin/job-center/executions/cancel',
  executionDetail: '/admin/job-center/executions/detail',
  executionLogs: '/admin/job-center/executions/logs',
  executionRetry: '/admin/job-center/executions/retry',
  executions: '/admin/job-center/executions',
  executorGroupDelete: '/admin/job-center/executor-groups/delete',
  executorGroupSave: '/admin/job-center/executor-groups/save',
  executorGroupStatus: '/admin/job-center/executor-groups/status',
  executorGroups: '/admin/job-center/executor-groups',
  executorGroupOptions: '/admin/job-center/executor-groups/options',
  jobApiCredential: '/admin/job-center/jobs/api-credential',
  jobDelete: '/admin/job-center/jobs/delete',
  jobDetail: '/admin/job-center/jobs/detail',
  jobs: '/admin/job-center/jobs',
  jobOptions: '/admin/job-center/jobs/options',
  jobSave: '/admin/job-center/jobs/save',
  jobStatus: '/admin/job-center/jobs/status',
  jobTrigger: '/admin/job-center/jobs/trigger',
  overview: '/admin/job-center/overview',
} as const;

export async function getJobCenterOverviewApi() {
  return requestClient.get<JobCenterApi.OverviewResult>(endpoints.overview);
}

export async function getExecutorGroupsApi(params: JobCenterApi.ExecutorGroupListParams = {}) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.ExecutorGroup>>(
    endpoints.executorGroups,
    { params },
  );
}

export async function getExecutorGroupOptionsApi() {
  return requestClient.get<{ items: JobCenterApi.ExecutorGroupOption[] }>(
    endpoints.executorGroupOptions,
  );
}

export async function saveExecutorGroupApi(data: JobCenterApi.ExecutorGroupSaveParams) {
  return requestClient.post<JobCenterApi.IdResult>(endpoints.executorGroupSave, data);
}

export async function deleteExecutorGroupApi(id: string) {
  return requestClient.post(endpoints.executorGroupDelete, { id });
}

export async function setExecutorGroupStatusApi(id: string, enabled: boolean) {
  return requestClient.post(endpoints.executorGroupStatus, { enabled, id });
}

export async function getAgentsApi(params: JobCenterApi.AgentListParams) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.Agent>>(endpoints.agents, {
    params,
  });
}

export async function generateAgentCredentialApi(data: JobCenterApi.AgentCredentialParams) {
  return requestClient.post<JobCenterApi.AgentCredentialResult>(endpoints.agentCredential, data);
}

export async function deleteAgentApi(id: string) {
  return requestClient.post(endpoints.agentDelete, { id });
}

export async function setAgentStatusApi(id: string, enabled: boolean) {
  return requestClient.post(endpoints.agentStatus, { enabled, id });
}

export async function drainAgentApi(id: string, draining: boolean) {
  return requestClient.post(endpoints.agentDrain, { draining, id });
}

export async function getJobsApi(params: JobCenterApi.JobListParams) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.Job>>(endpoints.jobs, { params });
}

export async function getJobOptionsApi() {
  return requestClient.get<{ items: JobCenterApi.JobOption[] }>(endpoints.jobOptions);
}

export async function saveJobApi(data: JobCenterApi.JobSaveParams) {
  return requestClient.post(endpoints.jobSave, data);
}

export async function getJobDetailApi(id: string) {
  return requestClient.get<JobCenterApi.JobDetail>(endpoints.jobDetail, { params: { id } });
}

export async function deleteJobApi(id: string) {
  return requestClient.post(endpoints.jobDelete, { id });
}

export async function setJobStatusApi(id: string, enabled: boolean) {
  return requestClient.post(endpoints.jobStatus, { enabled, id });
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

export async function generateJobApiCredentialApi(id: string) {
  return requestClient.post<JobCenterApi.ApiCredentialResult>(endpoints.jobApiCredential, { id });
}

export async function getExecutionsApi(params: JobCenterApi.ExecutionListParams) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.Execution>>(endpoints.executions, {
    params,
  });
}

export async function getExecutionDetailApi(id: string) {
  return requestClient.get<JobCenterApi.ExecutionDetail>(endpoints.executionDetail, {
    params: { id },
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

export async function getAlertRulesApi(params: JobCenterApi.PageParams = {}) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.AlertRule>>(endpoints.alertRules, {
    params,
  });
}

export async function saveAlertRuleApi(data: JobCenterApi.AlertRuleSaveParams) {
  return requestClient.post(endpoints.alertRulesSave, data);
}

export async function deleteAlertRuleApi(id: string) {
  return requestClient.post(endpoints.alertRulesDelete, { id });
}

export async function setAlertRuleStatusApi(id: string, enabled: boolean) {
  return requestClient.post(endpoints.alertRulesStatus, { enabled, id });
}

export async function getAlertEventsApi(params: JobCenterApi.AlertEventListParams = {}) {
  return requestClient.get<JobCenterApi.PageResult<JobCenterApi.AlertEvent>>(
    endpoints.alertEvents,
    {
      params,
    },
  );
}

export async function retryAlertEventApi(id: string) {
  return requestClient.post(endpoints.alertEventsRetry, { id });
}
