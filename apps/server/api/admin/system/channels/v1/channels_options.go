package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OptionsReq struct {
	g.Meta `path:"/channel-options" method:"get" tags:"通知中心" summary:"查询发布可选渠道及接收目标，不返回配置"`
}

type OptionsRes struct {
	Items []Option `json:"items"`
}
