package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 定时任务删除请求
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"定时任务管理" summary:"删除定时任务"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#cron.delete_ids_required|common.batch_limit"`
}

// DeleteRes 定时任务删除响应
type DeleteRes struct{}
