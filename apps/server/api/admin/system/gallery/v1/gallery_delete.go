package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// DeleteReq 从图库移除本租户的图片，图片文件仍保留在文件管理中
type DeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"图库管理" summary:"删除图库图片" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#gallery.delete_required|common.batch_limit"`
}

// DeleteRes 删除图库图片响应
type DeleteRes struct{}
