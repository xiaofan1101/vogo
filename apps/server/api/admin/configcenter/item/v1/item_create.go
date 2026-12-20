package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/items/create" method:"post" tags:"配置中心" summary:"新增配置项"`
	Fields
}

type CreateRes = configcenterapi.IdRes
