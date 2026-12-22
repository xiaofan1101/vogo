// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowInstance is the golang structure for table flow_instance.
type FlowInstance struct {
	Id             int64       `json:"id"              orm:"id"              description:""`
	TenantId       string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	DefinitionId   int64       `json:"definition_id"   orm:"definition_id"   description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	VersionId      int64       `json:"version_id"      orm:"version_id"      description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	Version        int         `json:"version"         orm:"version"         description:""`
	FlowName       string      `json:"flow_name"       orm:"flow_name"       description:""`
	Number         string      `json:"number"          orm:"number"          description:""`
	Title          string      `json:"title"           orm:"title"           description:""`
	InitiatorId    int64       `json:"initiator_id"    orm:"initiator_id"    description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	InitiatorName  string      `json:"initiator_name"  orm:"initiator_name"  description:""`
	DeptId         int64       `json:"dept_id"         orm:"dept_id"         description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	BusinessKey    string      `json:"business_key"    orm:"business_key"    description:""`
	RequestKey     string      `json:"request_key"     orm:"request_key"     description:""`
	RequestHash    string      `json:"request_hash"    orm:"request_hash"    description:""`
	Priority       string      `json:"priority"        orm:"priority"        description:""`
	Status         string      `json:"status"          orm:"status"          description:"running 进行中、returned 已退回、blocked 停在异常、approved 已通过、rejected 已拒绝、withdrawn 发起人撤回、cancelled 被终止（管理员终止、退回逾期、恢复备份）"`
	StepIndex      int         `json:"step_index"      orm:"step_index"      description:""`
	Round          int         `json:"round"           orm:"round"           description:""`
	Revision       int         `json:"revision"        orm:"revision"        description:""`
	FormData       *gjson.Json `json:"form_data"       orm:"form_data"       description:""`
	ConfigSnapshot *gjson.Json `json:"config_snapshot" orm:"config_snapshot" description:"不可变流程版本快照，历史查询不依赖配置对象"`
	CreatedAt      *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt      *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
	EndedAt        *gtime.Time `json:"ended_at"        orm:"ended_at"        description:"终态默认保留180天，按租户每批最多100条联动清理任务和事件"`
	ResubmitBy     *gtime.Time `json:"resubmit_by"     orm:"resubmit_by"     description:"退回后最晚重新提交时间，逾期由巡检终止；只在已退回时有值，NULL 表示没有期限"`
}
