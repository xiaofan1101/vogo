package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatsReq 租户统计请求
type StatsReq struct {
	g.Meta `path:"/stats" method:"get" tags:"租户管理" summary:"获取租户统计"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// StatsRes 租户统计响应
type StatsRes struct {
	UserCount    int64 `json:"userCount"`
	StorageUsage int64 `json:"storageUsage"`
}
