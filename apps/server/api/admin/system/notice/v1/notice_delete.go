package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 通知公告删除请求
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"通知中心-发布通知" summary:"删除通知公告"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#notice.delete_required|common.batch_limit"`
}

// DeleteRes 通知公告删除响应
type DeleteRes struct{}
