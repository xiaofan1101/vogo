package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	g.Meta            `path:"/items/sync-targets" method:"get" tags:"配置中心" summary:"配置项同步目标环境列表"`
	SourceNamespaceId int64 `json:"sourceNamespaceId" v:"required#config_center.source_namespace_id_required"`
}

type GetListRes struct {
	Items []ItemSyncTarget `json:"items"`
}
