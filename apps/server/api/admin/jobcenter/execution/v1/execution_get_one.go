package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetOneReq struct {
	g.Meta `path:"/executions/detail" method:"get" tags:"任务中心" summary:"执行记录详情"`
	Id     int64 `json:"id,string" v:"required#job.execution_id_required"`
}

type GetOneRes struct {
	Item
	TriggerParams map[string]any `json:"triggerParams"`
	Result        map[string]any `json:"result"`
	Shards        []ShardItem    `json:"shards"`
	Attempts      []AttemptItem  `json:"attempts" dc:"每个分片最近 3 次尝试，按分片、尝试序号升序；全部尝试通过分片尝试接口分页读取"`
}
