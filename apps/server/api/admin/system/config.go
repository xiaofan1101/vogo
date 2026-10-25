package system

import "github.com/gogf/gf/v2/frame/g"

// ConfigSettingsReq 读取当前租户在系统配置页可维护的配置
type ConfigSettingsReq struct {
	g.Meta `path:"/settings" method:"get" tags:"系统配置管理" summary:"获取系统配置"`
}

// ConfigSetting 一项配置及其当前生效值；名称、类型和取值范围由服务端定义。
type ConfigSetting struct {
	Key          string   `json:"key"`
	Group        string   `json:"group"`
	Name         string   `json:"name"`
	Remark       string   `json:"remark"`
	Kind         string   `json:"kind"`
	Value        string   `json:"value"`
	DefaultValue string   `json:"defaultValue"`
	Min          int64    `json:"min"`
	Max          int64    `json:"max"`
	Options      []string `json:"options"`
	// Inherit 为 true 时，租户没有设置会使用平台的值，可以恢复继承。
	Inherit bool `json:"inherit"`
	// Source 为 custom（已自定义）、platform（继承平台）或 default（默认值）。
	Source string `json:"source"`
}

// ConfigSettingsRes 系统配置
type ConfigSettingsRes struct {
	Items []ConfigSetting `json:"items"`
}

// ConfigSaveReq 在一个事务里保存整页配置，任一项无效时全部不写入
type ConfigSaveReq struct {
	g.Meta `path:"/settings" method:"post" tags:"系统配置管理" summary:"保存系统配置" transaction:"service"`
	// Values 是要保存的配置值；Reset 是要恢复继承或默认值的配置。
	Values map[string]string `json:"values"`
	Reset  []string          `json:"reset"`
}

// ConfigSaveRes 保存系统配置响应
type ConfigSaveRes struct{}
