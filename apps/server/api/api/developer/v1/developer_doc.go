package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DocReq struct {
	g.Meta   `path:"/developer/docs/detail" method:"get" tags:"开发者中心" summary:"开发者中心的一个接口文档；不用登录"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
	Code     string `json:"code" v:"required|max-length:128#openapi.code_required|openapi.code_too_long"`
}

type DocRes struct {
	DocItem
	Markdown string `json:"markdown"`
}
