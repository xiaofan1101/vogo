package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type DeleteReq struct {
	g.Meta `path:"/clusters/delete" method:"post" tags:"配置中心" summary:"删除环境集群"`
	Id     int64 `json:"id" v:"required#config_center.cluster_id_required"`
}

type DeleteRes = configcenterapi.EmptyRes
