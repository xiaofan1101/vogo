package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type DeleteReq struct {
	g.Meta `path:"/namespace-links/delete" method:"post" tags:"配置中心" summary:"删除共享命名空间关联"`
	Id     int64 `json:"id" v:"required#config_center.link_id_required"`
}

type DeleteRes = configcenterapi.EmptyRes
