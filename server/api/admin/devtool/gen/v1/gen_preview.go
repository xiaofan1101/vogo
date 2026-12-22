package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// PreviewReq 预览生成代码（基于配置ID）
type PreviewReq struct {
	g.Meta `path:"/preview" method:"get" tags:"代码生成" summary:"预览生成代码"`
	Id     int64 `json:"id" v:"required#devtool.id_required"`
}

type PreviewRes struct {
	Files []PreviewFile `json:"files"`
}
