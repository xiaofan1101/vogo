package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type DeleteReq struct {
	g.Meta      `path:"/items/delete" method:"post" tags:"配置中心" summary:"删除配置项"`
	NamespaceId int64   `json:"namespaceId" v:"required#config_center.namespace_id_required"`
	Ids         []int64 `json:"ids" v:"required|max-length:100#config_center.item_delete_select_required|common.batch_limit"`
}

type DeleteRes = configcenterapi.EmptyRes
