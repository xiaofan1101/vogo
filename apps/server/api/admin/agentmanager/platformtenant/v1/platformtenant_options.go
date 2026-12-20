package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OptionsReq struct {
	g.Meta `path:"/tenants/options" method:"get" tags:"Agent 管理" summary:"平台运行环境租户选项"`
}

type OptionsRes struct {
	Items []Option `json:"items"`
}
