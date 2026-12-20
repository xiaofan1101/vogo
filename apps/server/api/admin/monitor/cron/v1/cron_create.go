package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"定时任务管理" summary:"新增定时任务"`
	Fields
}

// CreateRes 定时任务编辑响应
type CreateRes struct{}
