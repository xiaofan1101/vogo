package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OptionsReq struct {
	g.Meta `path:"/options" method:"get" tags:"告警机器人" summary:"查询告警规则可选的告警机器人"`
}

type OptionsRes struct {
	Items []Option `json:"items"`
}
