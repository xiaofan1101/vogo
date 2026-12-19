package jobcenter

import "github.com/gogf/gf/v2/frame/g"

// JobSecretParamInput 是一个勾选了加密的参数：Python、Go 任务是脚本参数名，HTTP 任务是请求头名。
// Value 不传表示沿用已保存的值；列表里没有的名字会删掉已保存的值。
type JobSecretParamInput struct {
	Name  string  `json:"name" v:"required|max-length:128#job.secret_param_name_required|job.secret_param_name_invalid"`
	Value *string `json:"value,omitempty" v:"max-length:65536#job.handler_params_too_large" dc:"不超过 65536 个字符；脚本参数还受脚本说明的长度上限约束，HTTP 请求头不超过 8192 字节"`
}

type JobDependencyInput struct {
	JobId     int64  `json:"jobId,string" v:"required#job.dependency_job_id_required"`
	Condition string `json:"condition" v:"required|in:success,failure,completed#job.dependency_condition_required|job.dependency_condition_invalid"`
}

type JobItem struct {
	AuditInfo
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

type JobListReq struct {
	Filters       string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	g.Meta        `path:"/jobs" method:"get" tags:"任务中心" summary:"任务列表"`
	PageReq
	Keyword       string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	EnvironmentId int64  `json:"environmentId,string"`
	Status        string `json:"status" v:"in:disabled,enabled#common.status_invalid"`
	TriggerType   string `json:"triggerType" v:"in:cron,fixed_interval,fixed_delay,none#job.schedule_type_invalid"`
}

type JobListRes struct {
	Items []JobItem `json:"items"`
	Total int       `json:"total"`
}

type JobOption struct {
	Id   int64  `json:"id,string"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type JobOptionsReq struct {
	g.Meta `path:"/jobs/options" method:"get" tags:"任务中心" summary:"任务筛选与关联选项"`
}

type JobOptionsRes struct {
	Items []JobOption `json:"items"`
}

type JobDetailReq struct {
	g.Meta `path:"/jobs/detail" method:"get" tags:"任务中心" summary:"任务详情"`
	Id     int64 `json:"id,string" v:"required#job.job_id_required"`
}

type JobDetailRes struct {
	Id                   int64                `json:"id,string"`
	EnvironmentId        int64                `json:"environmentId,string"`
	AgentSelector        map[string]string    `json:"agentSelector"`
	DeptId               int64                `json:"deptId,string"`
	Code                 string               `json:"code"`
	Name                 string               `json:"name"`
	Description          string               `json:"description"`
	TriggerType          string               `json:"triggerType"`
	CronExpression       string               `json:"cronExpression"`
	Timezone             string               `json:"timezone"`
	IntervalSeconds      int                  `json:"intervalSeconds"`
	MisfirePolicy        string               `json:"misfirePolicy"`
	HandlerType          string               `json:"handlerType"`
	HandlerParams        map[string]any       `json:"handlerParams"`
	SecretParams         []string             `json:"secretParams" dc:"已保存值的加密参数名；值不返回"`
	RouteStrategy        string               `json:"routeStrategy"`
	BlockStrategy        string               `json:"blockStrategy"`
	TimeoutSeconds       int                  `json:"timeoutSeconds"`
	RetryCount           int                  `json:"retryCount"`
	RetryIntervalSeconds int                  `json:"retryIntervalSeconds"`
	ShardCount           int                  `json:"shardCount"`
	MaxConcurrency       int                  `json:"maxConcurrency"`
	Dependencies         []JobDependencyInput `json:"dependencies"`
	ApiTriggerEnabled    bool                 `json:"apiTriggerEnabled"`
	Status               string               `json:"status"`
	CreatedAt            string               `json:"createdAt"`
	UpdatedAt            string               `json:"updatedAt"`
}

type JobSaveReq struct {
	g.Meta               `path:"/jobs/save" method:"post" tags:"任务中心" summary:"保存任务"`
	Id                   int64                 `json:"id,string"`
	EnvironmentId        int64                 `json:"environmentId,string" v:"required#job.environment_id_required"`
	AgentSelector        map[string]string     `json:"agentSelector" v:"max-length:20#job.agent_selector_too_many" dc:"标签键不能为空且不超过128字节，值不超过512字节"`
	DeptId               int64                 `json:"deptId,string"`
	Code                 string                `json:"code" v:"required|length:1,64#job.code_required|job.code_too_long"`
	Name                 string                `json:"name" v:"required|length:1,128#job.name_required|job.name_too_long"`
	Description          string                `json:"description" v:"max-length:2000#job.description_too_long"`
	TriggerType          string                `json:"triggerType" v:"required|in:cron,fixed_interval,fixed_delay,none#job.schedule_type_required|job.schedule_type_invalid"`
	CronExpression       string                `json:"cronExpression" v:"max-length:128#job.cron_expression_too_long"`
	Timezone             string                `json:"timezone" d:"Asia/Shanghai" v:"max-length:64#job.timezone_too_long"`
	IntervalSeconds      int                   `json:"intervalSeconds" v:"min:0#job.interval_seconds_negative"`
	MisfirePolicy        string                `json:"misfirePolicy" d:"ignore" v:"in:ignore,fire_once,catch_up#job.misfire_policy_invalid"`
	HandlerType          string                `json:"handlerType" v:"required|in:http,python,go#job.handler_type_required|job.handler_type_invalid"`
	HandlerParams        map[string]any        `json:"handlerParams" dc:"不加密的任务配置：python、go 是 {script, params}，http 是 {url, method, headers, body}"`
	SecretParams         []JobSecretParamInput `json:"secretParams" v:"max-length:64#job.secret_params_too_many" dc:"勾选加密的参数，加密存储，执行快照不存"`
	RouteStrategy        string                `json:"routeStrategy" d:"inherit" v:"in:inherit,first,last,round_robin,random,consistent_hash,lfu,lru,failover,busyover,sharding_broadcast#job.route_strategy_invalid"`
	BlockStrategy        string                `json:"blockStrategy" d:"inherit" v:"in:inherit,serial,discard_later,cover_early#job.block_strategy_invalid"`
	TimeoutSeconds       int                   `json:"timeoutSeconds" v:"min:0|max:604800#job.timeout_seconds_out_of_range|job.timeout_seconds_out_of_range"`
	RetryCount           int                   `json:"retryCount" v:"min:0|max:100#job.retry_count_out_of_range|job.retry_count_out_of_range"`
	RetryIntervalSeconds int                   `json:"retryIntervalSeconds" v:"min:0|max:86400#job.retry_interval_out_of_range|job.retry_interval_out_of_range"`
	ShardCount           int                   `json:"shardCount" d:"1" v:"min:1|max:1000#job.shard_count_too_small|job.shard_count_too_large"`
	MaxConcurrency       int                   `json:"maxConcurrency" d:"1" v:"min:1|max:100000#job.max_concurrency_out_of_range|job.max_concurrency_out_of_range"`
	Dependencies         []JobDependencyInput  `json:"dependencies" v:"max-length:20#job.dependencies_too_many"`
	ApiTriggerEnabled    bool                  `json:"apiTriggerEnabled"`
	Enabled              bool                  `json:"enabled"`
}

type JobSaveRes = IdRes

type JobDeleteReq struct {
	g.Meta `path:"/jobs/delete" method:"post" tags:"任务中心" summary:"删除任务"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#job.job_select_required|common.batch_limit"`
}

type JobDeleteRes = EmptyRes

type JobStatusReq struct {
	g.Meta  `path:"/jobs/status" method:"post" tags:"任务中心" summary:"启停任务"`
	Ids     []int64 `json:"ids" v:"required|max-length:100#job.job_select_required|common.batch_limit"`
	Enabled bool    `json:"enabled"`
}

type JobStatusRes = EmptyRes

type JobTriggerReq struct {
	g.Meta    `path:"/jobs/trigger" method:"post" tags:"任务中心" summary:"手动触发任务"`
	Id        int64          `json:"id,string" v:"required#job.job_id_required"`
	RequestId string         `json:"requestId" v:"max-length:64#job.request_id_too_long"`
	Params    map[string]any `json:"params"`
}

type JobTriggerRes struct {
	ExecutionId int64 `json:"executionId,string"`
}

// JobScriptParam 是内置脚本说明里的一个参数。
type JobScriptParam struct {
	Name        string   `json:"name"`
	Type        string   `json:"type" dc:"string、integer、number、boolean"`
	Required    bool     `json:"required"`
	Description string   `json:"description"`
	MaxLength   int      `json:"maxLength"`
	Min         *float64 `json:"min"`
	Max         *float64 `json:"max"`
	Enum        []string `json:"enum"`
	Pattern     string   `json:"pattern"`
}

// JobScriptItem 是运行环境里 Agent 报上来的一个内置脚本；多个 Agent 报的说明不同时取最近注册的那一份。
type JobScriptItem struct {
	Type           string           `json:"type" dc:"python 或 go"`
	Name           string           `json:"name"`
	Description    string           `json:"description"`
	TimeoutSeconds int              `json:"timeoutSeconds"`
	Params         []JobScriptParam `json:"params"`
	Digest         string           `json:"digest" dc:"Python 脚本内容的 SHA-256"`
	AgentCount     int              `json:"agentCount" dc:"报了这个脚本的 Agent 数"`
}

type JobScriptListReq struct {
	g.Meta        `path:"/environments/scripts" method:"get" tags:"任务中心" summary:"运行环境里可用的内置脚本"`
	EnvironmentId int64 `json:"environmentId,string" v:"required#job.environment_id_required"`
}

type JobScriptListRes struct {
	Items []JobScriptItem `json:"items"`
}
