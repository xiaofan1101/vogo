package strategy

import "github.com/gogf/gf/v2/frame/g"

type SecurityEventListReq struct {
	g.Meta     `path:"/event/list" method:"get" tags:"安全检测" summary:"获取安全事件列表"`
	Page       int    `json:"page" d:"1" v:"min:1"`
	PageSize   int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	AttackType string `json:"attackType"`
	RiskLevel  string `json:"riskLevel"`
	Status     string `json:"status"`
	SourceIp   string `json:"sourceIp"`
	Username   string `json:"username"`
}

type SecurityEventListRes struct {
	Items []SecurityEventItem `json:"items"`
	Total int                 `json:"total"`
}

type SecurityEventItem struct {
	Id            int64  `json:"id,string"`
	EventType     string `json:"eventType"`
	AttackType    string `json:"attackType"`
	RiskLevel     string `json:"riskLevel"`
	RiskScore     int    `json:"riskScore"`
	SourceIp      string `json:"sourceIp"`
	Username      string `json:"username"`
	UserId        int64  `json:"userId,string"`
	Path          string `json:"path"`
	Method        string `json:"method"`
	UserAgent     string `json:"userAgent"`
	Evidence      string `json:"evidence"`
	Status        string `json:"status"`
	MatchedRuleId int64  `json:"matchedRuleId,string"`
	HandledBy     int64  `json:"handledBy,string"`
	HandledRemark string `json:"handledRemark"`
	CreatedAt     string `json:"createdAt"`
	HandledAt     string `json:"handledAt"`
}

type SecurityEventStatusReq struct {
	g.Meta `path:"/event/status" method:"post" tags:"安全检测" summary:"处理安全事件"`
	Id     int64  `json:"id" v:"required#安全事件ID不能为空"`
	Status string `json:"status" v:"required#处理状态不能为空"`
	Remark string `json:"remark"`
}

type SecurityEventStatusRes struct{}

type SecurityBlockIpListReq struct {
	g.Meta   `path:"/block-ip/list" method:"get" tags:"安全检测" summary:"获取 IP 封禁列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	Ip       string `json:"ip"`
	Status   int    `json:"status" d:"-1"`
}

type SecurityBlockIpListRes struct {
	Items []SecurityBlockIpItem `json:"items"`
	Total int                   `json:"total"`
}

type SecurityBlockIpItem struct {
	Id        int64  `json:"id,string"`
	Ip        string `json:"ip"`
	Reason    string `json:"reason"`
	Source    string `json:"source"`
	ExpiresAt string `json:"expiresAt"`
	Status    int    `json:"status"`
	CreatedAt string `json:"createdAt"`
}

type SecurityBlockIpEditReq struct {
	g.Meta    `path:"/block-ip/edit" method:"post" tags:"安全检测" summary:"创建或更新 IP 封禁"`
	Id        int64  `json:"id"`
	Ip        string `json:"ip" v:"required#IP不能为空"`
	Reason    string `json:"reason"`
	Source    string `json:"source" d:"manual"`
	ExpiresAt string `json:"expiresAt"`
	Status    int    `json:"status" d:"1"`
}

type SecurityBlockIpEditRes struct {
	Id int64 `json:"id,string"`
}

type SecurityBlockIpDeleteReq struct {
	g.Meta `path:"/block-ip/delete" method:"post" tags:"安全检测" summary:"删除 IP 封禁"`
	Ids    []int64 `json:"ids" v:"required#请选择要删除的 IP 封禁"`
}

type SecurityBlockIpDeleteRes struct{}

type SecurityAccountUnlockReq struct {
	g.Meta   `path:"/account/unlock" method:"post" tags:"安全检测" summary:"解锁账号"`
	Username string `json:"username" v:"required#账号不能为空"`
	UserId   int64  `json:"userId"`
}

type SecurityAccountUnlockRes struct{}

type SecurityStatsReq struct {
	g.Meta `path:"/stats" method:"get" tags:"安全检测" summary:"获取安全统计"`
	Days   int `json:"days" d:"7" v:"min:1|max:30"`
}

type SecurityStatsRes struct {
	OpenEvents     int                 `json:"openEvents"`
	HighRiskEvents int                 `json:"highRiskEvents"`
	BlockedIps     int                 `json:"blockedIps"`
	LockedAccounts int                 `json:"lockedAccounts"`
	AttackTrend    []SecurityTrendItem `json:"attackTrend"`
}

type SecurityTrendItem struct {
	Date       string `json:"date"`
	AttackType string `json:"attackType"`
	Count      int    `json:"count"`
}
