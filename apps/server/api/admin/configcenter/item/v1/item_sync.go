package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type SyncReq struct {
	g.Meta            `path:"/items/sync" method:"post" tags:"配置中心" summary:"同步配置项到其他环境草稿"`
	SourceNamespaceId int64   `json:"sourceNamespaceId" v:"required#config_center.source_namespace_id_required"`
	TargetClusterIds  []int64 `json:"targetClusterIds" v:"required|max-length:100#config_center.sync_target_required|config_center.sync_target_limit"`
	ItemIds           []int64 `json:"itemIds" v:"max-length:5000#config_center.sync_item_limit" dc:"为空表示同步全部配置项；一个命名空间最多 5000 个配置项"`
	Strategy          string  `json:"strategy" d:"cover" v:"in:cover,ignore#config_center.sync_strategy_invalid"`
}

type SyncRes struct {
	TargetCount  int `json:"targetCount"`
	ChangedCount int `json:"changedCount"`
}
