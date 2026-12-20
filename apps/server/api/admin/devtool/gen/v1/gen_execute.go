package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ExecuteReq 执行代码生成（基于配置ID）
type ExecuteReq struct {
	g.Meta `path:"/execute" method:"post" tags:"代码生成" summary:"执行代码生成" transaction:"service"`
	Id     int64 `json:"id" v:"required#devtool.id_required"`
}

type ExecuteRes struct {
	Files []string `json:"files"`
}
