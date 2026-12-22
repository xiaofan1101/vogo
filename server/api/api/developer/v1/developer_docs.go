package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DocsReq struct {
	g.Meta   `path:"/developer/docs" method:"get" tags:"开发者中心" summary:"开发者中心的接口文档目录；不用登录"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
}

type DocsRes struct {
	Items []DocItem `json:"items"`
}
