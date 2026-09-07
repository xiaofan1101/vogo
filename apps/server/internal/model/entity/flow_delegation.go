// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowDelegation is the golang structure for table flow_delegation.
type FlowDelegation struct {
	Id         int64       `json:"id"          orm:"id"          description:""`
	TenantId   string      `json:"tenant_id"   orm:"tenant_id"   description:""`
	UserId     int64       `json:"user_id"     orm:"user_id"     description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	DelegateId int64       `json:"delegate_id" orm:"delegate_id" description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
	StartsAt   *gtime.Time `json:"starts_at"   orm:"starts_at"   description:""`
	EndsAt     *gtime.Time `json:"ends_at"     orm:"ends_at"     description:""`
	Enabled    bool        `json:"enabled"     orm:"enabled"     description:""`
	Revision   int         `json:"revision"    orm:"revision"    description:""`
	UpdatedAt  *gtime.Time `json:"updated_at"  orm:"updated_at"  description:""`
}
