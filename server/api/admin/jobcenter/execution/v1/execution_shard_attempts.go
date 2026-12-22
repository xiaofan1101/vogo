package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	jobcenterapi "vogo/api/admin/jobcenter"
)

type ShardAttemptsReq struct {
	g.Meta `path:"/executions/shard-attempts" method:"get" tags:"任务中心" summary:"分页读取分片的全部执行尝试"`
	jobcenterapi.PageParams
	ExecutionId int64 `json:"executionId,string" v:"required#job.execution_id_required"`
	ShardId     int64 `json:"shardId,string" v:"required#job.shard_id_required"`
}

type ShardAttemptsRes struct {
	Items []AttemptItem `json:"items" dc:"按尝试序号升序"`
	Total int           `json:"total"`
}
