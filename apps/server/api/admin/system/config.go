package system

import "github.com/gogf/gf/v2/frame/g"

// ConfigSettingsReq 读取当前租户在系统配置页可维护的配置
type ConfigSettingsReq struct {
	g.Meta `path:"/settings" method:"get" tags:"系统配置管理" summary:"获取系统配置"`
}

// ConfigSetting 一项配置及其当前生效值；类型和取值范围由服务端定义，名称、说明和选项名称按请求语言翻译。
type ConfigSetting struct {
	Key          string         `json:"key"`
	Group        string         `json:"group"`
	Name         string         `json:"name"`
	Remark       string         `json:"remark"`
	Kind         string         `json:"kind"`
	Value        string         `json:"value"`
	DefaultValue string         `json:"defaultValue"`
	Min          int64          `json:"min"`
	Max          int64          `json:"max"`
	Options      []ConfigOption `json:"options"`
	// Inherit 为 true 时，租户没有设置会使用平台的值，可以恢复继承。
	Inherit bool `json:"inherit"`
	// Source 为 custom（已自定义）、platform（继承平台）或 default（默认值）。
	Source string `json:"source"`
	// Limit 是平台对租户取值的约束：max 不高于平台、min 不低于平台、subset 只能从平台允许的后缀中选；没有约束时为空。
	Limit string `json:"limit"`
	// PlatformValue 是 Limit 依据的平台值。
	PlatformValue string `json:"platformValue"`
	// Locked 为 true 时当前套餐不允许租户修改这一项（品牌设置），Value 是平台的值。
	Locked bool `json:"locked"`
	// SecretSet 为 true 时密文配置（kind 为 secret）已经设置；密文配置的 value 总是空，不返回内容。
	SecretSet bool `json:"secretSet"`
}

// ConfigOption 下拉、多选配置的一个选项。
type ConfigOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// ConfigGroup 系统配置页的一个分组，按显示顺序排列。
type ConfigGroup struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// ConfigSettingsRes 系统配置
type ConfigSettingsRes struct {
	Items  []ConfigSetting `json:"items"`
	Groups []ConfigGroup   `json:"groups"`
	// Observability 是处理本次请求的服务进程里，指标端点和链路追踪的实际状态；只返回给平台，租户为 null。
	Observability *ObservabilityStatus `json:"observability"`
	// ClientIP 是服务端识别到的本次请求的客户端 IP（按可信代理配置），与保存后台登录 IP 白名单时检查的是同一个地址；取不到时为空。
	ClientIP string `json:"clientIp"`
}

// ObservabilityStatus 指标端点和链路追踪的实际状态
type ObservabilityStatus struct {
	Metrics MetricsEndpointStatus `json:"metrics"`
	Tracing TracingExportStatus   `json:"tracing"`
}

// MetricsEndpointStatus 指标端点的实际状态；error 是最近一次按配置开启或换地址失败的原因，失败时保留原来的端点。
type MetricsEndpointStatus struct {
	Running       bool   `json:"running"`
	Address       string `json:"address"`
	TokenRequired bool   `json:"tokenRequired"`
	Error         string `json:"error"`
}

// TracingExportStatus 链路追踪的实际状态；collector 只含上报地址的协议和主机，lastExportError 是开启后最近一次发送失败的原因。
type TracingExportStatus struct {
	Running           bool   `json:"running"`
	Collector         string `json:"collector"`
	SamplePercent     int    `json:"samplePercent"`
	Error             string `json:"error"`
	LastExportError   string `json:"lastExportError"`
	LastExportErrorAt string `json:"lastExportErrorAt" dc:"最近一次发送失败的时间（UTC，RFC3339），没有失败为空"`
}

// ConfigSaveReq 在一个事务里保存整页配置，任一项无效时全部不写入
type ConfigSaveReq struct {
	g.Meta `path:"/settings" method:"post" tags:"系统配置管理" summary:"保存系统配置" transaction:"service"`
	// Values 是要保存的配置值；Reset 是要恢复继承或默认值的配置。
	Values map[string]string `json:"values" v:"max-length:100#config.save_too_many"`
	Reset  []string          `json:"reset" v:"max-length:100|foreach|max-length:128#config.reset_too_many||config.reset_key_too_long"`
}

// ConfigSaveRes 保存系统配置响应
type ConfigSaveRes struct{}

// ConfigChangeListReq 系统配置变更记录；key 为空时查看全部配置
type ConfigChangeListReq struct {
	g.Meta        `path:"/changes" method:"get" tags:"系统配置管理" summary:"获取系统配置变更记录"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Key           string `json:"key" v:"max-length:128#config.change_key_too_long"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

// ConfigChangeItem 一次配置变更；oldValue 为 null 表示修改前使用默认值或平台值，newValue 为 null 表示恢复默认
type ConfigChangeItem struct {
	AuditInfo
	Id       int64   `json:"id,string"`
	Key      string  `json:"key"`
	Name     string  `json:"name"`
	OldValue *string `json:"oldValue"`
	NewValue *string `json:"newValue"`
	// Secret 为 true 时是密文配置：oldValue、newValue 为空串表示「已设置」，不记内容。
	Secret bool `json:"secret"`
}

// ConfigChangeListRes 系统配置变更记录响应
type ConfigChangeListRes struct {
	Items []ConfigChangeItem `json:"items"`
	Total int                `json:"total"`
}
