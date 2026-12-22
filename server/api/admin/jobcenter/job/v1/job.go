package v1

import (
	jobcenterapi "vogo/api/admin/jobcenter"
)

// SecretParamInput 是一个勾选了加密的参数：Python、Go 任务是脚本参数名，HTTP 任务是请求头名。
// Value 不传表示沿用已保存的值；列表里没有的名字会删掉已保存的值。
type SecretParamInput struct {
	Name  string  `json:"name" v:"required|max-length:128#job.secret_param_name_required|job.secret_param_name_invalid"`
	Value *string `json:"value,omitempty" v:"max-length:65536#job.handler_params_too_large" dc:"不超过 65536 个字符；脚本参数还受脚本说明的长度上限约束，HTTP 请求头不超过 8192 字节"`
}

type DependencyInput struct {
	JobId     int64  `json:"jobId,string" v:"required#job.dependency_job_id_required"`
	Condition string `json:"condition" v:"required|in:success,failure,completed#job.dependency_condition_required|job.dependency_condition_invalid"`
}

type Item struct {
	ScheduleIssue       string `json:"scheduleIssue" dc:"最近未解决的调度问题：deferred、misfire、quota、unavailable 或 error，仅有执行查看权限时可见"`
	ScheduleIssueAt     string `json:"scheduleIssueAt" dc:"未触发的计划时间"`
	LastExecutionStatus string `json:"lastExecutionStatus"`
	LastSuccessAt       string `json:"lastSuccessAt"`
	jobcenterapi.AuditInfo
	Id                int64  `json:"id,string"`
	EnvironmentId     int64  `json:"environmentId,string"`
	EnvironmentName   string `json:"environmentName"`
	Code              string `json:"code"`
	Name              string `json:"name"`
	TriggerType       string `json:"triggerType"`
	CronExpression    string `json:"cronExpression"`
	Timezone          string `json:"timezone"`
	IntervalSeconds   int    `json:"intervalSeconds"`
	HandlerType       string `json:"handlerType"`
	RouteStrategy     string `json:"routeStrategy"`
	BlockStrategy     string `json:"blockStrategy"`
	ApiTriggerEnabled bool   `json:"apiTriggerEnabled"`
	Status            string `json:"status"`
	NextTriggerAt     string `json:"nextTriggerAt"`
	LastTriggeredAt   string `json:"lastTriggeredAt"`
}

type Option struct {
	Id   int64  `json:"id,string"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type Fields struct {
	EnvironmentId        int64              `json:"environmentId,string" v:"required#job.environment_id_required"`
	AgentSelector        map[string]string  `json:"agentSelector" v:"max-length:20#job.agent_selector_too_many" dc:"标签键不能为空且不超过128字节，值不超过512字节"`
	DeptId               int64              `json:"deptId,string"`
	Code                 string             `json:"code" v:"required|length:1,64#job.code_required|job.code_too_long"`
	Name                 string             `json:"name" v:"required|length:1,128#job.name_required|job.name_too_long"`
	Description          string             `json:"description" v:"max-length:2000#job.description_too_long"`
	TriggerType          string             `json:"triggerType" v:"required|in:cron,fixed_interval,fixed_delay,none#job.schedule_type_required|job.schedule_type_invalid"`
	CronExpression       string             `json:"cronExpression" v:"max-length:128#job.cron_expression_too_long"`
	Timezone             string             `json:"timezone" d:"Asia/Shanghai" v:"max-length:64#job.timezone_too_long"`
	IntervalSeconds      int                `json:"intervalSeconds" v:"min:0#job.interval_seconds_negative"`
	MisfirePolicy        string             `json:"misfirePolicy" d:"ignore" v:"in:ignore,fire_once,catch_up#job.misfire_policy_invalid"`
	HandlerType          string             `json:"handlerType" v:"required|in:http,python,go#job.handler_type_required|job.handler_type_invalid"`
	HandlerParams        map[string]any     `json:"handlerParams" dc:"不加密的任务配置：python、go 是 {script, params}，http 是 {url, method, headers, body}"`
	SecretParams         []SecretParamInput `json:"secretParams" v:"max-length:64#job.secret_params_too_many" dc:"勾选加密的参数，加密存储，执行快照不存"`
	RouteStrategy        string             `json:"routeStrategy" d:"inherit" v:"in:inherit,first,last,round_robin,random,consistent_hash,lfu,lru,failover,busyover,sharding_broadcast#job.route_strategy_invalid"`
	BlockStrategy        string             `json:"blockStrategy" d:"inherit" v:"in:inherit,serial,discard_later,cover_early#job.block_strategy_invalid"`
	TimeoutSeconds       int                `json:"timeoutSeconds" v:"min:0|max:604800#job.timeout_seconds_out_of_range|job.timeout_seconds_out_of_range"`
	RetryCount           int                `json:"retryCount" v:"min:0|max:100#job.retry_count_out_of_range|job.retry_count_out_of_range"`
	RetryIntervalSeconds int                `json:"retryIntervalSeconds" v:"min:0|max:86400#job.retry_interval_out_of_range|job.retry_interval_out_of_range"`
	ShardCount           int                `json:"shardCount" d:"1" v:"min:1|max:1000#job.shard_count_too_small|job.shard_count_too_large"`
	MaxConcurrency       int                `json:"maxConcurrency" d:"1" v:"min:1|max:100000#job.max_concurrency_out_of_range|job.max_concurrency_out_of_range"`
	Dependencies         []DependencyInput  `json:"dependencies" v:"max-length:20#job.dependencies_too_many"`
	ApiTriggerEnabled    bool               `json:"apiTriggerEnabled"`
	Enabled              bool               `json:"enabled"`
}
