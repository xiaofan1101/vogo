// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// ServerNodeLease is the golang structure for table server_node_lease.
type ServerNodeLease struct {
	NodeId      int         `json:"node_id"       orm:"node_id"       description:""`
	InstanceId  string      `json:"instance_id"   orm:"instance_id"   description:""`
	Hostname    string      `json:"hostname"      orm:"hostname"      description:""`
	PodName     string      `json:"pod_name"      orm:"pod_name"      description:""`
	PodUid      string      `json:"pod_uid"       orm:"pod_uid"       description:""`
	Ip          string      `json:"ip"            orm:"ip"            description:""`
	LeaseUntil  *gtime.Time `json:"lease_until"   orm:"lease_until"   description:""`
	LastRenewAt *gtime.Time `json:"last_renew_at" orm:"last_renew_at" description:""`
	CreatedAt   *gtime.Time `json:"created_at"    orm:"created_at"    description:""`
	UpdatedAt   *gtime.Time `json:"updated_at"    orm:"updated_at"    description:""`
}
