package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ConfirmReq 人工确认结果未知的执行
type ConfirmReq struct {
	g.Meta `path:"/log/confirm" method:"post" tags:"定时任务管理" summary:"人工确认结果未知的执行"`

	Ids []int64 `json:"ids" v:"required|max-length:100#common.batch_ids_required|common.batch_limit"`

	Result string `json:"result" v:"required|in:succeeded,failed#cron.confirm_result_required|cron.confirm_result_invalid"`
	Remark string `json:"remark" v:"required|max-length:255#cron.confirm_remark_required|cron.confirm_remark_too_long"`
}

// ConfirmRes 人工确认结果响应
type ConfirmRes struct{}
