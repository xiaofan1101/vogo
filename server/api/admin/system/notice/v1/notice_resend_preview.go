package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ResendPreviewReq 补发预览请求
type ResendPreviewReq struct {
	g.Meta `path:"/resend-preview" method:"get" tags:"通知中心-发布通知" summary:"预览补发通知公告的发送量"`
	Id     int64 `json:"id" v:"required|min:1#common.id_required|common.id_required"`
}

// ResendPreviewRes 补发预览
type ResendPreviewRes struct {
	SendPreview
}
