package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type StatusReq struct {
	g.Meta `path:"/items/status" method:"post" tags:"配置中心" summary:"修改配置项状态"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#config_center.item_select_required|common.batch_limit"`
	Status int     `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
}

type StatusRes = configcenterapi.EmptyRes
