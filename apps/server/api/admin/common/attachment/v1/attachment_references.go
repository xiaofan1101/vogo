package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ReferencesReq 查看附件被哪些业务记录引用
type ReferencesReq struct {
	g.Meta `path:"/references" method:"get" tags:"文件管理" summary:"查看附件引用"`
	Id     int64 `json:"id" v:"required#attachment.id_required"`
}

// ReferencesRes 附件引用
type ReferencesRes struct {
	Items []Reference `json:"items"`
}
