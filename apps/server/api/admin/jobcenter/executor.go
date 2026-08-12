package jobcenter

import "github.com/gogf/gf/v2/frame/g"

type ExecutorGroupItem struct {
	Id               int64  `json:"id,string"`
	Code             string `json:"code"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	Status           string `json:"status"`
	RouteStrategy    string `json:"routeStrategy"`
	BlockStrategy    string `json:"blockStrategy"`
	MaxConcurrency   int    `json:"maxConcurrency"`
	TrustedExecution bool   `json:"trustedExecution"`
	AgentCount       int    `json:"agentCount"`
	OnlineAgentCount int    `json:"onlineAgentCount"`
	UpdatedAt        string `json:"updatedAt"`
}

type ExecutorGroupListReq struct {
	g.Meta `path:"/executor-groups" method:"get" tags:"任务中心" summary:"执行器组列表"`
	PageReq
	Keyword string `json:"keyword"`
	Status  string `json:"status" v:"in:disabled,enabled"`
}

type ExecutorGroupListRes struct {
	Items []ExecutorGroupItem `json:"items"`
	Total int                 `json:"total"`
}

type ExecutorGroupOption struct {
	Id               int64  `json:"id,string"`
	Code             string `json:"code"`
	Name             string `json:"name"`
	TrustedExecution bool   `json:"trustedExecution"`
}

type ExecutorGroupOptionsReq struct {
	g.Meta `path:"/executor-groups/options" method:"get" tags:"任务中心" summary:"任务可用执行器组选项"`
}

type ExecutorGroupOptionsRes struct {
	Items []ExecutorGroupOption `json:"items"`
}

type ExecutorGroupSaveReq struct {
	g.Meta           `path:"/executor-groups/save" method:"post" tags:"任务中心" summary:"保存执行器组"`
	Id               int64  `json:"id,string"`
	Code             string `json:"code" v:"required|length:1,64#执行器组编码不能为空|执行器组编码不能超过64个字符"`
	Name             string `json:"name" v:"required|length:1,128#执行器组名称不能为空|执行器组名称不能超过128个字符"`
	Description      string `json:"description"`
	RouteStrategy    string `json:"routeStrategy" v:"required|in:first,last,round_robin,random,consistent_hash,lfu,lru,failover,busyover,sharding_broadcast#路由策略不能为空|路由策略不合法"`
	BlockStrategy    string `json:"blockStrategy" v:"required|in:serial,discard_later,cover_early#阻塞策略不能为空|阻塞策略不合法"`
	MaxConcurrency   int    `json:"maxConcurrency" v:"min:1|max:100000"`
	TrustedExecution bool   `json:"trustedExecution"`
	Enabled          bool   `json:"enabled"`
}

type ExecutorGroupSaveRes = IdRes

type ExecutorGroupDeleteReq struct {
	g.Meta `path:"/executor-groups/delete" method:"post" tags:"任务中心" summary:"删除执行器组"`
	Id     int64 `json:"id,string" v:"required#执行器组 ID 不能为空"`
}

type ExecutorGroupDeleteRes = EmptyRes

type ExecutorGroupStatusReq struct {
	g.Meta  `path:"/executor-groups/status" method:"post" tags:"任务中心" summary:"启停执行器组"`
	Id      int64 `json:"id,string" v:"required#执行器组 ID 不能为空"`
	Enabled bool  `json:"enabled"`
}

type ExecutorGroupStatusRes = EmptyRes

type AgentItem struct {
	Id             int64  `json:"id,string"`
	GroupId        int64  `json:"groupId,string"`
	GroupName      string `json:"groupName"`
	AgentId        string `json:"agentId"`
	Name           string `json:"name"`
	Hostname       string `json:"hostname"`
	Ip             string `json:"ip"`
	Version        string `json:"version"`
	Os             string `json:"os"`
	Arch           string `json:"arch"`
	Status         string `json:"status"`
	TotalSlots     int    `json:"totalSlots"`
	AvailableSlots int    `json:"availableSlots"`
	LastSeenAt     string `json:"lastSeenAt"`
	UpdatedAt      string `json:"updatedAt"`
}

type AgentListReq struct {
	g.Meta `path:"/agents" method:"get" tags:"任务中心" summary:"Agent 列表"`
	PageReq
	Keyword string `json:"keyword"`
	GroupId int64  `json:"groupId,string"`
	Status  string `json:"status" v:"in:pending,online,offline,draining,disabled,revoked"`
}

type AgentListRes struct {
	Items []AgentItem `json:"items"`
	Total int         `json:"total"`
}

type AgentCredentialReq struct {
	g.Meta  `path:"/agents/credential" method:"post" tags:"任务中心" summary:"签发或轮换 Agent 凭证"`
	Id      int64  `json:"id,string"`
	GroupId int64  `json:"groupId,string"`
	AgentId string `json:"agentId" v:"length:0,128#Agent 标识不能超过128个字符"`
	Name    string `json:"name" v:"length:0,128#Agent 名称不能超过128个字符"`
}

type AgentCredentialRes struct {
	Id        int64  `json:"id,string"`
	TokenId   string `json:"tokenId"`
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
}

type AgentStatusReq struct {
	g.Meta  `path:"/agents/status" method:"post" tags:"任务中心" summary:"启停 Agent"`
	Id      int64 `json:"id,string" v:"required#Agent ID 不能为空"`
	Enabled bool  `json:"enabled"`
}

type AgentStatusRes = EmptyRes

type AgentDrainReq struct {
	g.Meta   `path:"/agents/drain" method:"post" tags:"任务中心" summary:"切换 Agent 排空状态"`
	Id       int64 `json:"id,string" v:"required#Agent ID 不能为空"`
	Draining bool  `json:"draining"`
}

type AgentDrainRes = EmptyRes

type AgentDeleteReq struct {
	g.Meta `path:"/agents/delete" method:"post" tags:"任务中心" summary:"删除 Agent"`
	Id     int64 `json:"id,string" v:"required#Agent ID 不能为空"`
}

type AgentDeleteRes = EmptyRes
