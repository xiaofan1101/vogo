package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/apps/create" method:"post" tags:"配置中心" summary:"新增配置应用"`
	Fields
}

type CreateRes = configcenterapi.IdRes
