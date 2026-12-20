package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ExportReq struct {
	g.Meta      `path:"/items/export" method:"get" tags:"配置中心" summary:"导出配置项"`
	NamespaceId int64 `json:"namespaceId" v:"required#config_center.namespace_id_required"`
}

type ExportRes struct {
	Items []ImportItem `json:"items"`
}
