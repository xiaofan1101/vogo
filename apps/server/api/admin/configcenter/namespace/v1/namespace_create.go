package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/namespaces/create" method:"post" tags:"配置中心" summary:"新增命名空间"`
	Fields
}

type CreateRes = configcenterapi.IdRes
