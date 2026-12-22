package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OptionsReq struct {
	g.Meta `path:"/environments/options" method:"get" tags:"任务中心" summary:"Task Agent 运行环境选项"`
}

type OptionsRes struct {
	Items []Option `json:"items"`
}
