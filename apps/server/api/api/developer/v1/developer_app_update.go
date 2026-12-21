package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AppUpdateReq struct {
	g.Meta      `path:"/developer/apps/update" method:"post" tags:"开发者中心" summary:"修改应用的名称、说明和 IP 白名单" auth:"memberSession"`
	Id          int64    `json:"id" v:"required|min:1#common.id_required|common.id_required"`
	Name        string   `json:"name" v:"required|max-length:100#openapi.app_name_required|openapi.app_name_too_long"`
	Description string   `json:"description" v:"max-length:500#openapi.app_text_too_long"`
	IpAllowlist []string `json:"ipAllowlist" v:"max-length:50|foreach|max-length:64#openapi.ip_allowlist_too_many||openapi.ip_allowlist_entry_too_long"`
}

type AppUpdateRes struct{}
