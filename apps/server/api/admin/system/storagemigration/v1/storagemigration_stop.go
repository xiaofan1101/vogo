package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StopReq 停止进行中的存储迁移；已迁移的文件保持在目标存储
type StopReq struct {
	g.Meta `path:"/migrations/stop" method:"post" tags:"存储配置" summary:"停止存储迁移"`
	Id     int64 `json:"id" v:"required#storage.migration_required"`
}

// StopRes 停止存储迁移响应
type StopRes struct{}
