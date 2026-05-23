package tenant

import "github.com/gogf/gf/v2/frame/g"

// TenantPublicConfigReq 租户公开配置请求
type TenantPublicConfigReq struct {
	g.Meta   `path:"/config" method:"get" tags:"租户公开配置" summary:"获取租户公开配置"`
	TenantId string `json:"tenantId"`
	Host     string `json:"host"`
}

// TenantPublicConfigRes 租户公开配置响应
type TenantPublicConfigRes struct {
	TenantId               string                 `json:"tenantId"`
	Name                   string                 `json:"name"`
	SystemName             string                 `json:"systemName"`
	Domain                 string                 `json:"domain"`
	Logo                   string                 `json:"logo"`
	Theme                  map[string]interface{} `json:"theme"`
	AdminEntryEnabled      bool                   `json:"adminEntryEnabled"`
	DefaultHomePath        string                 `json:"defaultHomePath"`
	LoginCaptchaEnabled    bool                   `json:"loginCaptchaEnabled"`
	RememberAccountEnabled bool                   `json:"rememberAccountEnabled"`
	MaintenanceEnabled     bool                   `json:"maintenanceEnabled"`
	MaintenanceMessage     string                 `json:"maintenanceMessage"`
}
