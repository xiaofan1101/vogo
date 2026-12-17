package monitor

import "github.com/gogf/gf/v2/frame/g"

type MonitorRangeReq struct {
	Range string `json:"range" d:"24h" v:"in:1h,24h,7d,30d#monitor.range_invalid"`
}

type OverviewReq struct {
	g.Meta `path:"/overview" method:"get" tags:"可观测中心" summary:"获取监控大盘"`
	MonitorRangeReq
}

type OverviewRes struct {
	Range   string                 `json:"range"`
	Since   string                 `json:"since"`
	Until   string                 `json:"until"`
	Summary MonitorOverviewSummary `json:"summary"`
}

type MonitorOverviewSummary struct {
	RequestCount        int64   `json:"requestCount"`
	ErrorRate           float64 `json:"errorRate"`
	P95Ms               float64 `json:"p95Ms"`
	SlowCount           int64   `json:"slowCount"`
	ActiveMemberCount   int64   `json:"activeMemberCount"`
	OnlineAdminCount    int     `json:"onlineAdminCount"`
	PendingTaskCount    int64   `json:"pendingTaskCount"`
	UnavailableServices int     `json:"unavailableServices"`
	FiringAlertCount    int64   `json:"firingAlertCount"`
	TelemetryDropped    uint64  `json:"telemetryDropped"`
}

type RequestTrendReq struct {
	g.Meta `path:"/requests/trend" method:"get" tags:"可观测中心" summary:"获取请求趋势"`
	MonitorRangeReq
}

type RequestTrendRes struct {
	Range string                    `json:"range"`
	Items []MonitorRequestTrendItem `json:"items"`
}

type MonitorRequestTrendItem struct {
	At           string  `json:"at"`
	RequestCount int64   `json:"requestCount"`
	ErrorCount   int64   `json:"errorCount"`
	ErrorRate    float64 `json:"errorRate"`
	AverageMs    float64 `json:"averageMs"`
	P95Ms        float64 `json:"p95Ms"`
}

type RequestModulesReq struct {
	g.Meta `path:"/requests/modules" method:"get" tags:"可观测中心" summary:"获取请求模块排行"`
	MonitorRangeReq
}

type RequestModulesRes struct {
	Items []MonitorModuleItem `json:"items"`
}

type MonitorModuleItem struct {
	Module       string  `json:"module"`
	RequestCount int64   `json:"requestCount"`
	ErrorCount   int64   `json:"errorCount"`
	ErrorRate    float64 `json:"errorRate"`
	AverageMs    float64 `json:"averageMs"`
	P95Ms        float64 `json:"p95Ms"`
}

type SlowRoutesReq struct {
	g.Meta `path:"/requests/slow" method:"get" tags:"可观测中心" summary:"获取慢接口排行"`
	MonitorRangeReq
}

type SlowRoutesRes struct {
	Items []MonitorSlowRouteItem `json:"items"`
}

type MonitorSlowRouteItem struct {
	Method       string  `json:"method"`
	Route        string  `json:"route"`
	RequestCount int64   `json:"requestCount"`
	SlowCount    int64   `json:"slowCount"`
	AverageMs    float64 `json:"averageMs"`
	MaximumMs    int64   `json:"maximumMs"`
	P95Ms        float64 `json:"p95Ms"`
}

type HostTrendReq struct {
	g.Meta `path:"/hosts/trend" method:"get" tags:"可观测中心" summary:"获取主机历史趋势"`
	MonitorRangeReq
}

type HostTrendRes struct {
	Range string                 `json:"range"`
	Items []MonitorHostTrendItem `json:"items"`
}

type MonitorHostTrendItem struct {
	At                string  `json:"at"`
	InstanceId        string  `json:"instanceId"`
	Available         bool    `json:"available"`
	CpuPercent        float64 `json:"cpuPercent"`
	MemoryPercent     float64 `json:"memoryPercent"`
	DiskPercent       float64 `json:"diskPercent"`
	ProcessCpuPercent float64 `json:"processCpuPercent"`
	ProcessMemory     int64   `json:"processMemory"`
	DatabaseAvailable bool    `json:"databaseAvailable"`
	RedisAvailable    bool    `json:"redisAvailable"`
	Message           string  `json:"message"`
}

type AlertRuleListReq struct {
	g.Meta   `path:"/alert-rules/list" method:"get" tags:"系统告警" summary:"获取告警规则"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Status   int    `json:"status"`
	Metric   string `json:"metric" v:"max-length:64#monitor.metric_unsupported"`
	Name     string `json:"name" v:"max-length:128#monitor.rule_name_too_long"`
}

type AlertRuleListRes struct {
	Items []MonitorAlertRuleItem `json:"items"`
	Total int                    `json:"total"`
}

type AlertRuleSaveReq struct {
	g.Meta          `path:"/alert-rules/save" method:"post" tags:"系统告警" summary:"保存告警规则"`
	Id              int64    `json:"id"`
	Name            string   `json:"name" v:"required|max-length:128#monitor.rule_name_required|monitor.rule_name_too_long"`
	Metric          string   `json:"metric" v:"required|max-length:64#monitor.metric_required|monitor.metric_unsupported"`
	Comparator      string   `json:"comparator" v:"required|max-length:8#monitor.comparator_required|monitor.comparator_unsupported"`
	Threshold       float64  `json:"threshold"`
	WindowMinutes   int      `json:"windowMinutes" v:"min:1|max:1440#monitor.window_minutes_invalid|monitor.window_minutes_invalid"`
	ConsecutiveHits int      `json:"consecutiveHits" v:"min:1|max:60#monitor.consecutive_hits_invalid|monitor.consecutive_hits_invalid"`
	CooldownSeconds int      `json:"cooldownSeconds" v:"min:60|max:604800#monitor.cooldown_too_short|monitor.cooldown_too_long"`
	Channels        []string `json:"channels" v:"required|max-length:3|foreach|length:0,16#monitor.channel_empty|monitor.channels_too_many||monitor.channel_unsupported"`
	Receivers       []string `json:"receivers" v:"required|max-length:20|foreach|length:0,2048#monitor.receiver_required|monitor.receivers_too_many||monitor.receiver_too_long"`
	SilencedUntil   string   `json:"silencedUntil" v:"max-length:40#monitor.silenced_until_invalid"`
	Status          int      `json:"status" v:"in:1,2#common.status_invalid"`
	Sort            int      `json:"sort"`
	Remark          string   `json:"remark" v:"max-length:1000#monitor.rule_remark_too_long"`
}

type AlertRuleSaveRes struct {
	Id int64 `json:"id,string"`
}

type AlertRuleDeleteReq struct {
	g.Meta `path:"/alert-rules/delete" method:"post" tags:"系统告警" summary:"删除告警规则"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#monitor.rule_ids_required|common.batch_limit"`
}

type AlertRuleDeleteRes struct{}

type AlertRuleStatusReq struct {
	g.Meta `path:"/alert-rules/status" method:"post" tags:"系统告警" summary:"修改告警规则状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#monitor.rule_ids_required|common.batch_limit"`
	Status int     `json:"status" v:"in:1,2#common.status_invalid"`
}

type AlertRuleStatusRes struct{}

type AlertRuleSilenceReq struct {
	g.Meta `path:"/alert-rules/silence" method:"post" tags:"系统告警" summary:"静默告警规则"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
	Until  string  `json:"until" v:"max-length:40#monitor.silenced_until_invalid"`
}

type AlertRuleSilenceRes struct{}

type AlertChannelTestReq struct {
	g.Meta   `path:"/alert-rules/test-channel" method:"post" tags:"系统告警" summary:"测试告警通知渠道"`
	Channel  string `json:"channel" v:"required|in:inbox,email,webhook#monitor.channel_empty|monitor.channel_unsupported"`
	Receiver string `json:"receiver" v:"required|max-length:2048#monitor.receiver_required|monitor.receiver_too_long"`
}

type AlertChannelTestRes struct {
	ReceiverMasked string `json:"receiverMasked"`
}

type MonitorAlertRuleItem struct {
	AuditInfo
	Id              int64    `json:"id,string"`
	Name            string   `json:"name"`
	Metric          string   `json:"metric"`
	Comparator      string   `json:"comparator"`
	Threshold       float64  `json:"threshold"`
	WindowMinutes   int      `json:"windowMinutes"`
	ConsecutiveHits int      `json:"consecutiveHits"`
	CooldownSeconds int      `json:"cooldownSeconds"`
	Channels        []string `json:"channels"`
	Receivers       []string `json:"receivers"`
	SilencedUntil   string   `json:"silencedUntil"`
	Status          int      `json:"status"`
	Sort            int      `json:"sort"`
	Remark          string   `json:"remark"`
}

type AlertIncidentListReq struct {
	g.Meta     `path:"/alert-incidents/list" method:"get" tags:"系统告警" summary:"获取告警事件"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Status     string `json:"status" v:"max-length:24#monitor.incident_status_invalid"`
	Metric     string `json:"metric" v:"max-length:64#monitor.metric_unsupported"`
	RuleId     int64  `json:"ruleId"`
	ExactTotal bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

type AlertIncidentListRes struct {
	Items       []MonitorAlertIncidentItem `json:"items"`
	Total       int                        `json:"total"`
	TotalCapped bool                       `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

type AlertIncidentDetailReq struct {
	g.Meta `path:"/alert-incidents/detail" method:"get" tags:"系统告警" summary:"获取告警事件详情"`
	Id     int64 `json:"id" v:"required#monitor.incident_id_required"`
}

type AlertIncidentDetailRes struct {
	Item MonitorAlertIncidentItem `json:"item"`
}

type AlertIncidentActionReq struct {
	Id int64 `json:"id" v:"required#monitor.incident_id_required"`
}

type AlertIncidentAcknowledgeReq struct {
	g.Meta `path:"/alert-incidents/acknowledge" method:"post" tags:"系统告警" summary:"确认告警事件"`

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`
}

type AlertIncidentAcknowledgeRes struct{}

type AlertIncidentResolveReq struct {
	g.Meta `path:"/alert-incidents/resolve" method:"post" tags:"系统告警" summary:"解决告警事件"`
	AlertIncidentActionReq
}

type AlertIncidentResolveRes struct{}

type MonitorAlertIncidentItem struct {
	Id              int64                      `json:"id,string"`
	RuleId          int64                      `json:"ruleId,string"`
	RuleName        string                     `json:"ruleName"`
	Metric          string                     `json:"metric"`
	Status          string                     `json:"status"`
	CurrentValue    float64                    `json:"currentValue"`
	ThresholdValue  float64                    `json:"thresholdValue"`
	StartedAt       string                     `json:"startedAt"`
	LastSeenAt      string                     `json:"lastSeenAt"`
	AcknowledgedBy  int64                      `json:"acknowledgedBy,string"`
	AcknowledgedAt  string                     `json:"acknowledgedAt"`
	ResolvedBy      int64                      `json:"resolvedBy,string"`
	ResolvedAt      string                     `json:"resolvedAt"`
	OccurrenceCount int                        `json:"occurrenceCount"`
	Summary         string                     `json:"summary"`
	CreatedAt       string                     `json:"createdAt"`
	UpdatedAt       string                     `json:"updatedAt"`
	Deliveries      []MonitorAlertDeliveryItem `json:"deliveries"`
}

type MonitorAlertDeliveryItem struct {
	Id             int64  `json:"id,string"`
	Channel        string `json:"channel"`
	ReceiverMasked string `json:"receiverMasked"`
	Status         string `json:"status"`
	RetryCount     int    `json:"retryCount"`
	ScheduledAt    string `json:"scheduledAt"`
	SentAt         string `json:"sentAt"`
	Error          string `json:"error"`
}
