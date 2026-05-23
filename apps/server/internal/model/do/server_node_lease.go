// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ServerNodeLease is the golang structure of table server_node_lease for DAO operations like Where/Data.
type ServerNodeLease struct {
	g.Meta      `orm:"table:server_node_lease, do:true"`
	NodeId      any         //
	InstanceId  any         //
	Hostname    any         //
	PodName     any         //
	PodUid      any         //
	Ip          any         //
	LeaseUntil  *gtime.Time //
	LastRenewAt *gtime.Time //
	CreatedAt   *gtime.Time //
	UpdatedAt   *gtime.Time //
}
