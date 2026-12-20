package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type DeleteReq struct {
	g.Meta `path:"/apps/delete" method:"post" tags:"配置中心" summary:"删除配置应用"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#config_center.app_select_required|common.batch_limit"`
}

type DeleteRes = configcenterapi.EmptyRes
