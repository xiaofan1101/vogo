package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ShardResultReq struct {
	g.Meta      `path:"/executions/shard-result" method:"get" tags:"任务中心" summary:"执行分片完整结果"`
	ExecutionId int64 `json:"executionId,string" v:"required#job.execution_id_required"`
	ShardId     int64 `json:"shardId,string" v:"required#job.shard_id_required"`
}

type ShardResultRes struct {
	ShardId    int64          `json:"shardId,string"`
	ShardIndex int            `json:"shardIndex"`
	Status     string         `json:"status"`
	Result     map[string]any `json:"result"`
}
