package v1

// Settings 是外发目标的连接设置（不含密钥），各类型只用到其中一部分。
type Settings struct {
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

// TargetItem 是一个外发目标的配置和状态，不含密钥。
type TargetItem struct {
	Id             int64    `json:"id,string"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	Enabled        bool     `json:"enabled"`
	LogTypes       []string `json:"logTypes"`
	TenantScope    string   `json:"tenantScope"`
	ScopeTenantIds []string `json:"scopeTenantIds"`
	IncludeBodies  bool     `json:"includeBodies"`
	Settings       Settings `json:"settings"`
	SecretSet      bool     `json:"secretSet"`
	Revision       int      `json:"revision"`
	EffectiveFrom  string   `json:"effectiveFrom"`
	LastSuccessAt  string   `json:"lastSuccessAt"`
	LastError      string   `json:"lastError"`
	LastErrorAt    string   `json:"lastErrorAt"`
	RuntimeDropped int64    `json:"runtimeDropped" dc:"各节点无法补发而丢弃的服务运行日志行数"`
	CreatedAt      string   `json:"createdAt"`
	UpdatedAt      string   `json:"updatedAt"`
}

type BacklogItem struct {
	TenantId string `json:"tenantId"`
	LogType  string `json:"logType"`
	Count    int    `json:"count"`
	Capped   bool   `json:"capped" dc:"超过统计上限（1 万条）"`
}

type NoticeItem struct {
	TenantId string `json:"tenantId"`
	Username string `json:"username"`
	Kind     string `json:"kind" dc:"通知事件：started 开始外发、disabled 停用、deleted 删除"`
	SentAt   string `json:"sentAt"`
}

type Fields struct {
	Name           string   `json:"name" v:"required|max-length:64#logforward.name_invalid|logforward.name_invalid"`
	Kind           string   `json:"kind" v:"required|in:kafka,elasticsearch,splunk,http#logforward.kind_invalid|logforward.kind_invalid"`
	Enabled        bool     `json:"enabled"`
	LogTypes       []string `json:"logTypes" v:"required|max-length:7|foreach|max-length:32#logforward.log_types_required|logforward.log_type_invalid||logforward.log_type_invalid"`
	TenantScope    string   `json:"tenantScope" v:"max-length:16#logforward.scope_invalid" dc:"平台目标的租户范围：platform、all、include、exclude；租户目标忽略"`
	ScopeTenantIds []string `json:"scopeTenantIds" v:"max-length:500|foreach|max-length:32#logforward.scope_tenants_invalid||logforward.scope_tenants_invalid"`
	IncludeBodies  bool     `json:"includeBodies"`
	Settings       Settings `json:"settings"`
	Secret         string   `json:"secret" v:"max-length:4096#logforward.secret_required"`
	KeepSecret     bool     `json:"keepSecret"`
}
