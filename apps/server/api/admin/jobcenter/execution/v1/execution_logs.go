package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type LogsReq struct {
	g.Meta      `path:"/executions/logs" method:"get" tags:"任务中心" summary:"增量读取执行日志"`
	ExecutionId int64  `json:"executionId,string" v:"required#job.execution_id_required"`
	Cursor      string `json:"cursor" v:"max-length:64#job.log_cursor_invalid"`
	Limit       int    `json:"limit" d:"200" v:"min:1|max:1000#common.page_size_too_small|common.page_size_max_1000" dc:"本页最多条数；本页日志内容累计超过 1 MiB 时提前结束并返回 hasMore"`
}

type LogsRes struct {
	Items      []LogItem `json:"items"`
	NextCursor string    `json:"nextCursor" dc:"下一页游标；没有新日志时返回请求时的游标"`
	HasMore    bool      `json:"hasMore" dc:"本页因条数或字节上限提前结束，按 nextCursor 可继续读取"`
	Terminal   bool      `json:"terminal"`
}
