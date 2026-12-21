package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PortalLegalReq struct {
	g.Meta   `path:"/site/legal" method:"get" tags:"官网" summary:"获取用户协议或隐私政策"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
	Kind     string `json:"kind" v:"required|in:terms,privacy,developer#content.legal_kind_required|content.legal_kind_terms_or_privacy" dc:"terms 为用户协议，privacy 为隐私政策，developer 为开发者协议"`
}

type PortalLegalRes struct {
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Content string `json:"content" dc:"Markdown 正文，系统名称和客服邮箱的占位符已替换"`
	Version string `json:"version" dc:"协议版本：正文的最后修改时间（UTC，RFC3339 秒级）；使用内置模板时为模板的发布时间"`
}
