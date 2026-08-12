package jobcenter

import "github.com/gogf/gf/v2/frame/g"

type OverviewReq struct {
	g.Meta `path:"/overview" method:"get" tags:"任务中心" summary:"任务中心概览"`
}

type OverviewRes struct {
	JobCount              int `json:"jobCount"`
	EnabledJobCount       int `json:"enabledJobCount"`
	AgentCount            int `json:"agentCount"`
	OnlineAgentCount      int `json:"onlineAgentCount"`
	RunningExecutionCount int `json:"runningExecutionCount"`
	TodayExecutionCount   int `json:"todayExecutionCount"`
	TodaySuccessCount     int `json:"todaySuccessCount"`
	TodayFailedCount      int `json:"todayFailedCount"`
}
