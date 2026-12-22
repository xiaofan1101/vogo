package v1

import "github.com/gogf/gf/v2/frame/g"

type PreviewCronReq struct {
	g.Meta         `path:"/jobs/preview-cron" method:"get" tags:"任务中心" summary:"预览任务 Cron 的下五次触发时间"`
	CronExpression string `json:"cronExpression" v:"required|max-length:128#job.cron_expression_invalid|job.cron_expression_too_long"`
	Timezone       string `json:"timezone" v:"max-length:64#job.timezone_too_long"`
}

type PreviewCronRes struct {
	Times []string `json:"times" dc:"按任务时区展示，含 UTC 偏移"`
}
