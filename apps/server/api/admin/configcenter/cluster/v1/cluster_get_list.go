package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta        `path:"/clusters" method:"get" tags:"配置中心" summary:"环境集群列表"`
	EnvironmentId int64 `json:"environmentId" v:"required#config_center.environment_id_required"`
}

type GetListRes struct {
	Items []Item `json:"items"`
}
