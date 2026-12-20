package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type DeleteReq struct {
	g.Meta `path:"/namespaces/delete" method:"post" tags:"配置中心" summary:"删除命名空间"`
	Id     int64 `json:"id" v:"required#config_center.namespace_id_required"`
}

type DeleteRes = configcenterapi.EmptyRes
