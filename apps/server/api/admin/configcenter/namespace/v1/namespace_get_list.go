package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta    `path:"/namespaces" method:"get" tags:"配置中心" summary:"集群命名空间列表"`
	ClusterId int64 `json:"clusterId" v:"required#config_center.cluster_id_required"`
}

type GetListRes struct {
	Items []Item `json:"items"`
}
