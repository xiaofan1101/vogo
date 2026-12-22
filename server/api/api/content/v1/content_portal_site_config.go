package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PortalSiteConfigReq struct {
	g.Meta   `path:"/site/config" method:"get" tags:"官网" summary:"获取官网站点配置"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
}

type PortalSiteConfigRes struct {
	TenantId               string `json:"tenantId"`
	Name                   string `json:"name"`
	SystemName             string `json:"systemName"`
	Domain                 string `json:"domain"`
	Logo                   string `json:"logo" dc:"Logo，空表示使用内置 Logo"`
	Favicon                string `json:"favicon" dc:"浏览器标签图标，空表示使用内置图标"`
	PrimaryColor           string `json:"primaryColor" dc:"品牌主色 #RRGGBB，空表示使用模板默认色"`
	CopyrightOwner         string `json:"copyrightOwner" dc:"版权所有方，未设置时为系统名称"`
	ICP                    string `json:"icp" dc:"备案号"`
	ServicePhone           string `json:"servicePhone" dc:"客服电话"`
	ServiceEmail           string `json:"serviceEmail" dc:"客服邮箱"`
	AdminEntryEnabled      bool   `json:"adminEntryEnabled"`
	DefaultHomePath        string `json:"defaultHomePath"`
	RememberAccountEnabled bool   `json:"rememberAccountEnabled"`
	Template               string `json:"template" dc:"官网模板：clean / gradient / midnight"`
	DeveloperPortal        bool   `json:"developerPortal" dc:"是否开启开发者中心"`
}
