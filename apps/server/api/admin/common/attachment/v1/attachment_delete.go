package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 附件删除请求
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"文件管理" summary:"删除附件"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#attachment.delete_required|common.batch_limit"`
}

// DeleteRes 附件删除响应
type DeleteRes struct{}
