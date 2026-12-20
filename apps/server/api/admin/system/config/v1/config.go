package v1

// Setting 一项配置及其当前生效值；类型和取值范围由服务端定义，名称、说明和选项名称按请求语言翻译。
type Setting struct {
	Key          string   `json:"key"`
	Group        string   `json:"group"`
	Name         string   `json:"name"`
	Remark       string   `json:"remark"`
	Kind         string   `json:"kind"`
	Value        string   `json:"value"`
	DefaultValue string   `json:"defaultValue"`
	Min          int64    `json:"min"`
	Max          int64    `json:"max"`
	Options      []Option `json:"options"`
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

// Option 下拉、多选配置的一个选项。
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Group 系统配置页的一个分组，按显示顺序排列。
type Group struct {
	Key   string `json:"key"`
	Title string `json:"title"`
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
