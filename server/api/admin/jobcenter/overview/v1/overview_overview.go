package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OverviewReq struct {
	g.Meta `path:"/overview" method:"get" tags:"任务中心" summary:"任务中心概览"`
}

type ExecutionBucket struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Total    int    `json:"total"`
	Abnormal int    `json:"abnormal"`
}

type FailureRank struct {
	JobId    int64  `json:"jobId,string"`
	JobName  string `json:"jobName"`
	Failures int    `json:"failures"`
}

type OverviewRes struct {
	TodayFrom             string            `json:"todayFrom" dc:"系统时区当日创建时间起点，含"`
	TodayTo               string            `json:"todayTo" dc:"系统时区次日创建时间起点，不含"`
	QueuedExecutionCount  int               `json:"queuedExecutionCount"`
	TodayTimedOutCount    int               `json:"todayTimedOutCount"`
	Trend                 []ExecutionBucket `json:"trend" dc:"今日每小时创建的执行数、失败和超时合计"`
	FailureRanking        []FailureRank     `json:"failureRanking" dc:"今日失败和超时合计前五，仅有执行记录查看权限时返回"`
	JobCount              int               `json:"jobCount"`
	EnabledJobCount       int               `json:"enabledJobCount"`
	AgentCount            int               `json:"agentCount"`
	OnlineAgentCount      int               `json:"onlineAgentCount"`
	RunningExecutionCount int               `json:"runningExecutionCount"`
	TodayExecutionCount   int               `json:"todayExecutionCount"`
	TodaySuccessCount     int               `json:"todaySuccessCount"`
	TodayFailedCount      int               `json:"todayFailedCount"`
}
