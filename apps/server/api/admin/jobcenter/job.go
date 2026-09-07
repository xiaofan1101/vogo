package jobcenter

import "github.com/gogf/gf/v2/frame/g"

type JobDependencyInput struct {
	JobId     int64  `json:"jobId,string" v:"required#依赖任务 ID 不能为空"`
	Condition string `json:"condition" v:"required|in:success,failure,completed#依赖条件不能为空|依赖条件不合法"`
}

type JobItem struct {
	APIRoleId   int64  `json:"apiRoleId,string"`
	APIRoleName string `json:"apiRoleName"`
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
	Filters string `json:"filters" v:"max-length:8192" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	g.Meta  `path:"/jobs" method:"get" tags:"任务中心" summary:"任务列表"`
	PageReq
	Keyword       string `json:"keyword"`
	EnvironmentId int64  `json:"environmentId,string"`
	Status        string `json:"status" v:"in:disabled,enabled"`
	TriggerType   string `json:"triggerType" v:"in:cron,fixed_interval,fixed_delay,none"`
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
	Id     int64 `json:"id,string" v:"required#任务 ID 不能为空"`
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
	Id                   int64                `json:"id,string"`
	EnvironmentId        int64                `json:"environmentId,string" v:"required#运行环境 ID 不能为空"`
	AgentSelector        map[string]string    `json:"agentSelector"`
	DeptId               int64                `json:"deptId,string"`
	Code                 string               `json:"code" v:"required|length:1,64#任务编码不能为空|任务编码不能超过64个字符"`
	Name                 string               `json:"name" v:"required|length:1,128#任务名称不能为空|任务名称不能超过128个字符"`
	Description          string               `json:"description"`
	TriggerType          string               `json:"triggerType" v:"required|in:cron,fixed_interval,fixed_delay,none#调度类型不能为空|调度类型不合法"`
	CronExpression       string               `json:"cronExpression"`
	Timezone             string               `json:"timezone" d:"Asia/Shanghai"`
	IntervalSeconds      int                  `json:"intervalSeconds" v:"min:0"`
	MisfirePolicy        string               `json:"misfirePolicy" d:"ignore" v:"in:ignore,fire_once,catch_up"`
	HandlerType          string               `json:"handlerType" v:"required|in:http,command,shell,python,nodejs,php,powershell#处理器类型不能为空|处理器类型不合法"`
	HandlerParams        map[string]any       `json:"handlerParams"`
	RouteStrategy        string               `json:"routeStrategy" d:"inherit" v:"in:inherit,first,last,round_robin,random,consistent_hash,lfu,lru,failover,busyover,sharding_broadcast"`
	BlockStrategy        string               `json:"blockStrategy" d:"inherit" v:"in:inherit,serial,discard_later,cover_early"`
	TimeoutSeconds       int                  `json:"timeoutSeconds" v:"min:0|max:604800"`
	RetryCount           int                  `json:"retryCount" v:"min:0|max:100"`
	RetryIntervalSeconds int                  `json:"retryIntervalSeconds" v:"min:0|max:86400"`
	ShardCount           int                  `json:"shardCount" d:"1" v:"min:1|max:10000"`
	MaxConcurrency       int                  `json:"maxConcurrency" d:"1" v:"min:1|max:100000"`
	Dependencies         []JobDependencyInput `json:"dependencies"`
	ApiTriggerEnabled    bool                 `json:"apiTriggerEnabled"`
	Enabled              bool                 `json:"enabled"`
}

type JobSaveRes = IdRes

type JobDeleteReq struct {
	g.Meta `path:"/jobs/delete" method:"post" tags:"任务中心" summary:"删除任务"`
	Ids    []int64 `json:"ids" v:"required#请选择任务"`
}

type JobDeleteRes = EmptyRes

type JobStatusReq struct {
	g.Meta  `path:"/jobs/status" method:"post" tags:"任务中心" summary:"启停任务"`
	Ids     []int64 `json:"ids" v:"required#请选择任务"`
	Enabled bool    `json:"enabled"`
}

type JobStatusRes = EmptyRes

type JobTriggerReq struct {
	g.Meta    `path:"/jobs/trigger" method:"post" tags:"任务中心" summary:"手动触发任务"`
	Id        int64          `json:"id,string" v:"required#任务 ID 不能为空"`
	RequestId string         `json:"requestId"`
	Params    map[string]any `json:"params"`
}

type JobTriggerRes struct {
	ExecutionId int64 `json:"executionId,string"`
}

type JobAPICredentialReq struct {
	APIRoleId int64 `json:"apiRoleId" v:"required|min:1"`
	g.Meta    `path:"/jobs/api-credential" method:"post" tags:"任务中心" summary:"签发或轮换 API 触发凭证"`
	Id        int64 `json:"id,string" v:"required#任务 ID 不能为空"`
}

type JobAPICredentialRes struct {
	TokenId   string `json:"tokenId"`
	Token     string `json:"token"`
	CreatedAt string `json:"createdAt"`
}
