package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetOneReq struct {
	g.Meta `path:"/jobs/detail" method:"get" tags:"任务中心" summary:"任务详情"`
	Id     int64 `json:"id,string" v:"required#job.job_id_required"`
}

type GetOneRes struct {
	Id                   int64             `json:"id,string"`
	EnvironmentId        int64             `json:"environmentId,string"`
	AgentSelector        map[string]string `json:"agentSelector"`
	DeptId               int64             `json:"deptId,string"`
	Code                 string            `json:"code"`
	Name                 string            `json:"name"`
	Description          string            `json:"description"`
	TriggerType          string            `json:"triggerType"`
	CronExpression       string            `json:"cronExpression"`
	Timezone             string            `json:"timezone"`
	IntervalSeconds      int               `json:"intervalSeconds"`
	MisfirePolicy        string            `json:"misfirePolicy"`
	HandlerType          string            `json:"handlerType"`
	HandlerParams        map[string]any    `json:"handlerParams"`
	SecretParams         []string          `json:"secretParams" dc:"已保存值的加密参数名；值不返回"`
	RouteStrategy        string            `json:"routeStrategy"`
	BlockStrategy        string            `json:"blockStrategy"`
	TimeoutSeconds       int               `json:"timeoutSeconds"`
	RetryCount           int               `json:"retryCount"`
	RetryIntervalSeconds int               `json:"retryIntervalSeconds"`
	ShardCount           int               `json:"shardCount"`
	MaxConcurrency       int               `json:"maxConcurrency"`
	Dependencies         []DependencyInput `json:"dependencies"`
	ApiTriggerEnabled    bool              `json:"apiTriggerEnabled"`
	Status               string            `json:"status"`
	CreatedAt            string            `json:"createdAt"`
	UpdatedAt            string            `json:"updatedAt"`
}
