package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	configcenterapi "vogo/api/admin/configcenter"
)

type GetListReq struct {
	g.Meta          `path:"/namespace-links" method:"get" tags:"配置中心" summary:"共享命名空间关联列表"`
	TargetClusterId int64 `json:"targetClusterId" v:"required#config_center.target_cluster_id_required"`
}

type GetListRes struct {
	Items []configcenterapi.NamespaceLinkItem `json:"items"`
}
