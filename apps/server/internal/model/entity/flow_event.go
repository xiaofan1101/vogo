// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowEvent is the golang structure for table flow_event.
type FlowEvent struct {
	Id          int64       `json:"id"           orm:"id"           description:""`
	TenantId    string      `json:"tenant_id"    orm:"tenant_id"    description:""`
	InstanceId  int64       `json:"instance_id"  orm:"instance_id"  description:"同租户强关系，写入时验证，随父记录清理"`
	TaskId      int64       `json:"task_id"      orm:"task_id"      description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	ActorId     int64       `json:"actor_id"     orm:"actor_id"     description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	ActorName   string      `json:"actor_name"   orm:"actor_name"   description:""`
	Action      string      `json:"action"       orm:"action"       description:""`
	Comment     string      `json:"comment"      orm:"comment"      description:""`
	RequestKey  string      `json:"request_key"  orm:"request_key"  description:""`
	RequestHash string      `json:"request_hash" orm:"request_hash" description:""`
	CreatedAt   *gtime.Time `json:"created_at"   orm:"created_at"   description:""`
}
