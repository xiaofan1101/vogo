package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ImportReq struct {
	g.Meta      `path:"/items/import" method:"post" tags:"配置中心" summary:"导入配置项"`
	NamespaceId int64        `json:"namespaceId" v:"required#config_center.namespace_id_required"`
	Items       []ImportItem `json:"items" v:"required|max-length:2000#config_center.import_items_required|config_center.import_limit"`
	Replace     bool         `json:"replace"`
}

type ImportRes struct {
	Count int `json:"count"`
}
