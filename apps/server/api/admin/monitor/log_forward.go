package monitor

import "github.com/gogf/gf/v2/frame/g"

// LogForwardSettings 是外发目标的连接设置（不含密钥），各类型只用到其中一部分。
type LogForwardSettings struct {
	Brokers       []string `json:"brokers" v:"max-length:20|foreach|max-length:255#logforward.broker_invalid||logforward.broker_invalid" dc:"Kafka 地址（host:port）"`
	Topic         string   `json:"topic" v:"max-length:249#logforward.topic_required" dc:"Kafka topic"`
	SASLMechanism string   `json:"saslMechanism" v:"max-length:16#logforward.sasl_invalid" dc:"Kafka 认证方式：空、PLAIN、SCRAM-SHA-256、SCRAM-SHA-512"`
	TLS           bool     `json:"tls" dc:"Kafka 是否用 TLS"`
	Username      string   `json:"username" v:"max-length:128#logforward.username_required" dc:"Kafka SASL 或 Elasticsearch basic 认证的用户名"`
	URL           string   `json:"url" v:"max-length:512#logforward.url_invalid" dc:"Elasticsearch、Splunk HEC 或通用 HTTP 的地址"`
	Index         string   `json:"index" v:"max-length:128#logforward.index_invalid" dc:"Elasticsearch 索引名（可含 {yyyy.MM.dd}）或 Splunk index"`
	AuthMode      string   `json:"authMode" v:"max-length:16#logforward.auth_mode_invalid" dc:"Elasticsearch 认证方式：none、apikey、basic"`
	SourceType    string   `json:"sourceType" v:"max-length:128#logforward.source_type_invalid" dc:"Splunk sourcetype"`
	HeaderName    string   `json:"headerName" v:"max-length:64#logforward.header_name_invalid" dc:"通用 HTTP 带认证值的请求头名"`
}

// LogForwardTargetItem 是一个外发目标的配置和状态，不含密钥。
type LogForwardTargetItem struct {
	Id             int64              `json:"id,string"`
	Name           string             `json:"name"`
	Kind           string             `json:"kind"`
	Enabled        bool               `json:"enabled"`
	LogTypes       []string           `json:"logTypes"`
	TenantScope    string             `json:"tenantScope"`
	ScopeTenantIds []string           `json:"scopeTenantIds"`
	IncludeBodies  bool               `json:"includeBodies"`
	Settings       LogForwardSettings `json:"settings"`
	SecretSet      bool               `json:"secretSet"`
	Revision       int                `json:"revision"`
	EffectiveFrom  string             `json:"effectiveFrom"`
	LastSuccessAt  string             `json:"lastSuccessAt"`
	LastError      string             `json:"lastError"`
	LastErrorAt    string             `json:"lastErrorAt"`
	RuntimeDropped int64              `json:"runtimeDropped" dc:"各节点无法补发而丢弃的服务运行日志行数"`
	CreatedAt      string             `json:"createdAt"`
	UpdatedAt      string             `json:"updatedAt"`
}

// LogForwardListReq 外发目标列表：平台租户看到平台目标，其他租户看到本租户的目标。
type LogForwardListReq struct {
	g.Meta `path:"/list" method:"get" tags:"日志外发" summary:"获取日志外发目标列表"`
}

type LogForwardListRes struct {
	Items []LogForwardTargetItem `json:"items"`
}

// LogForwardSaveReq 新建或修改外发目标；id 为空表示新建。密钥留空且 keepSecret 为 true 时沿用已保存的。
type LogForwardSaveReq struct {
	g.Meta         `path:"/save" method:"post" tags:"日志外发" summary:"保存日志外发目标"`
	Id             int64              `json:"id,string"`
	Name           string             `json:"name" v:"required|max-length:64#logforward.name_invalid|logforward.name_invalid"`
	Kind           string             `json:"kind" v:"required|in:kafka,elasticsearch,splunk,http#logforward.kind_invalid|logforward.kind_invalid"`
	Enabled        bool               `json:"enabled"`
	LogTypes       []string           `json:"logTypes" v:"required|max-length:7|foreach|max-length:32#logforward.log_types_required|logforward.log_type_invalid||logforward.log_type_invalid"`
	TenantScope    string             `json:"tenantScope" v:"max-length:16#logforward.scope_invalid" dc:"平台目标的租户范围：platform、all、include、exclude；租户目标忽略"`
	ScopeTenantIds []string           `json:"scopeTenantIds" v:"max-length:500|foreach|max-length:32#logforward.scope_tenants_invalid||logforward.scope_tenants_invalid"`
	IncludeBodies  bool               `json:"includeBodies"`
	Settings       LogForwardSettings `json:"settings"`
	Secret         string             `json:"secret" v:"max-length:4096#logforward.secret_required"`
	KeepSecret     bool               `json:"keepSecret"`
}

type LogForwardSaveRes struct {
	Id int64 `json:"id,string"`
}

// LogForwardStatusReq 启用或停用外发目标。
type LogForwardStatusReq struct {
	g.Meta `path:"/status" method:"post" tags:"日志外发" summary:"启用或停用日志外发目标"`

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`

	Enabled bool `json:"enabled"`
}

type LogForwardStatusRes struct{}

// LogForwardDeleteReq 删除外发目标。
type LogForwardDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"日志外发" summary:"删除日志外发目标"`
	Id     int64 `json:"id,string" v:"required#logforward.target_not_found"`
}

type LogForwardDeleteRes struct{}

// LogForwardTestReq 用保存的配置发一条测试日志。
type LogForwardTestReq struct {
	g.Meta `path:"/test" method:"post" tags:"日志外发" summary:"测试日志外发目标"`
	Id     int64 `json:"id,string" v:"required#logforward.target_not_found"`
}

type LogForwardTestRes struct{}

// LogForwardResendReq 从指定时间重新发送；logTypes 为空表示全部种类。
type LogForwardResendReq struct {
	g.Meta   `path:"/resend" method:"post" tags:"日志外发" summary:"从指定时间重新发送日志"`
	Id       int64    `json:"id,string" v:"required#logforward.target_not_found"`
	From     string   `json:"from" v:"required|max-length:40#logforward.resend_time_invalid|logforward.resend_time_invalid" dc:"开始时间，RFC3339（带时区）"`
	LogTypes []string `json:"logTypes" v:"max-length:7|foreach|max-length:32#logforward.log_type_invalid||logforward.log_type_invalid"`
}

type LogForwardResendRes struct{}

// LogForwardBacklogReq 外发目标还没发出的日志条数。
type LogForwardBacklogReq struct {
	g.Meta `path:"/backlog" method:"get" tags:"日志外发" summary:"获取日志外发积压"`
	Id     int64 `json:"id,string" v:"required#logforward.target_not_found"`
}

type LogForwardBacklogItem struct {
	TenantId string `json:"tenantId"`
	LogType  string `json:"logType"`
	Count    int    `json:"count"`
	Capped   bool   `json:"capped" dc:"超过统计上限（1 万条）"`
}

type LogForwardBacklogRes struct {
	Items []LogForwardBacklogItem `json:"items"`
}

// LogForwardNoticesReq 平台目标给各租户管理员发过的通知（已通知的租户）。
type LogForwardNoticesReq struct {
	g.Meta `path:"/notices" method:"get" tags:"日志外发" summary:"获取已通知的租户"`
	Id     int64 `json:"id,string" v:"required#logforward.target_not_found"`
}

type LogForwardNoticeItem struct {
	TenantId string `json:"tenantId"`
	Username string `json:"username"`
	Kind     string `json:"kind" dc:"通知事件：started 开始外发、disabled 停用、deleted 删除"`
	SentAt   string `json:"sentAt"`
}

type LogForwardNoticesRes struct {
	Items []LogForwardNoticeItem `json:"items"`
}
