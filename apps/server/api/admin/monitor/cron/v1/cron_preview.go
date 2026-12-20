package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// PreviewReq 预览 Cron 表达式接下来的触发时间
type PreviewReq struct {
	g.Meta     `path:"/preview" method:"get" tags:"定时任务管理" summary:"预览触发时间"`
	Expression string `json:"expression" v:"required|max-length:64#cron.expression_required|cron.expression_too_long"`
}

// PreviewRes 接下来的触发时间
type PreviewRes struct {
	Valid bool     `json:"valid"`
	Times []string `json:"times"`
}
