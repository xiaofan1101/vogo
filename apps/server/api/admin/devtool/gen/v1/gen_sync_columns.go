package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// SyncColumnsReq 同步表字段
type SyncColumnsReq struct {
	g.Meta `path:"/sync-columns" method:"post" tags:"代码生成" summary:"同步表字段"`
	Id     int64 `json:"id" v:"required#devtool.id_required"`
	Reset  bool  `json:"reset"` // true=重置为默认推断值，false=合并同步
}

type SyncColumnsRes struct{}
