// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysComputeAgent is the golang structure of table sys_compute_agent for DAO operations like Where/Data.
type SysComputeAgent struct {
	g.Meta                 `orm:"table:sys_compute_agent, do:true"`
	AgentId                any         //
	Hostname               any         //
	Version                any         //
	Capabilities           *gjson.Json //
	CertificateFingerprint any         //
	CertificatePem         any         //
	AllowedIpCidrs         *gjson.Json //
	RegisterStatus         any         //
	DispatchStatus         any         //
	OnlineStatus           any         //
	TotalSlots             any         //
	AvailableSlots         any         //
	LastSeenAt             *gtime.Time //
	RegisteredAt           *gtime.Time //
	UpdatedAt              *gtime.Time //
	ApprovedBy             any         //
	ApprovedAt             *gtime.Time //
	DisabledAt             *gtime.Time //
	Remark                 any         //
	AgentIp                *gjson.Json //
}
