package tenant

import "github.com/gogf/gf/v2/frame/g"

// TenantPublicConfigReq 租户公开配置请求
type TenantPublicConfigReq struct {
	g.Meta   `path:"/config" method:"get" tags:"租户公开配置" summary:"获取租户公开配置"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#tenant.host_too_long"`
}

// TenantPublicConfigRes 租户公开配置响应
type TenantPublicConfigRes struct {
	TenantId               string `json:"tenantId"`
	Name                   string `json:"name"`
	SystemName             string `json:"systemName"`
	Domain                 string `json:"domain"`
	Logo                   string `json:"logo" dc:"Logo，空表示使用内置 Logo"`
	LogoDark               string `json:"logoDark" dc:"暗色 Logo，空表示使用 Logo"`
	Favicon                string `json:"favicon" dc:"浏览器标签图标，空表示使用内置图标"`
	PrimaryColor           string `json:"primaryColor" dc:"品牌主色 #RRGGBB，空表示使用默认颜色"`
	DefaultAppearance      string `json:"defaultAppearance" dc:"默认外观：auto / light / dark"`
	LoginSlogan            string `json:"loginSlogan" dc:"登录页标语，空表示使用内置标语"`
	LoginImage             string `json:"loginImage" dc:"登录页配图，空表示使用内置配图"`
	CopyrightOwner         string `json:"copyrightOwner" dc:"版权所有方，未设置时为系统名称"`
	ICP                    string `json:"icp" dc:"备案号"`
	AdminEntryEnabled      bool   `json:"adminEntryEnabled"`
	DefaultHomePath        string `json:"defaultHomePath"`
	RememberAccountEnabled bool   `json:"rememberAccountEnabled"`
	LoginCaptchaRequired   bool   `json:"loginCaptchaRequired" dc:"后台登录每次都要图形验证码，登录页一打开就显示验证码"`
	MaintenanceEnabled     bool   `json:"maintenanceEnabled"`
	MaintenanceMessage     string `json:"maintenanceMessage"`
}
