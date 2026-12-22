package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DocReq struct {
	g.Meta `path:"/apis/doc" method:"get" tags:"API 管理" summary:"开放接口的接口文档（按界面语言选中文或英文）"`
	Code   string `json:"code" v:"required|max-length:128#openapi.code_required|openapi.code_too_long"`
}

type DocRes struct {
	Markdown string `json:"markdown"`
}
