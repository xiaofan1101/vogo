package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// SettingsReq 读取当前租户在系统配置页可维护的配置
type SettingsReq struct {
	g.Meta `path:"/settings" method:"get" tags:"系统配置管理" summary:"获取系统配置"`
}

// SettingsRes 系统配置
type SettingsRes struct {
	Items  []Setting `json:"items"`
	Groups []Group   `json:"groups"`
	// Observability 是处理本次请求的服务进程里，指标端点和链路追踪的实际状态；只返回给平台，租户为 null。
	Observability *ObservabilityStatus `json:"observability"`
}
