package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type UpdateReq struct {
	g.Meta `path:"/environments/update" method:"post" tags:"配置中心" summary:"修改应用环境"`
	Fields
	Id int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

type UpdateRes = configcenterapi.IdRes
