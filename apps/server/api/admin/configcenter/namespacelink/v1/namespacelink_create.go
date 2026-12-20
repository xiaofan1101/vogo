package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/namespace-links/create" method:"post" tags:"配置中心" summary:"新增共享命名空间关联"`
	Fields
}

type CreateRes = configcenterapi.IdRes
