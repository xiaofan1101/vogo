package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OptionsReq struct {
	g.Meta `path:"/jobs/options" method:"get" tags:"任务中心" summary:"任务筛选与关联选项"`
}

type OptionsRes struct {
	Items []Option `json:"items"`
}
