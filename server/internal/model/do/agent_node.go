// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentNode is the golang structure of table agent_node for DAO operations like Where/Data.
type AgentNode struct {
	g.Meta                 `orm:"table:agent_node, do:true"`
	Id                     any         //
	TenantId               any         //
	RuntimeEnvironmentId   any         //
	MachineId              any         // 宿主机器稳定标识，同一机器上的不同 Agent 实例共享
	AgentType              any         //
	AgentId                any         // 具体 Agent 实例标识，同一机器可运行多个不同类型或同类型实例
	Name                   any         //
	TokenId                any         //
	SecretHash             any         // 完整 Bearer token 的 SHA-256 哈希，不保存明文凭证
	Hostname               any         //
	Ip                     any         //
	Version                any         //
	Os                     any         //
	Arch                   any         //
	Labels                 *gjson.Json //
	Capabilities           *gjson.Json //
	Scripts                *gjson.Json // Agent 注册时报的内置脚本说明（类型、名称、参数清单、内容摘要），只能按名称启动这些脚本
	TotalSlots             any         //
	AvailableSlots         any         //
	ConfigRevision         any         //
	Status                 any         //
	DrainRequested         any         // 管理员要求排空；Agent 停机时自己报的排空只记在 status，重启后不保留
	RegisteredAt           *gtime.Time //
	LastSeenAt             *gtime.Time //
	CredentialExpiresAt    *gtime.Time //
	CertificateFingerprint any         //
	CreatedBy              any         //
	UpdatedBy              any         //
	DeletedBy              any         //
	CreatedAt              *gtime.Time //
	UpdatedAt              *gtime.Time //
	DeletedAt              *gtime.Time //
	HostDisks              *gjson.Json // 所在机器最近一次上报的磁盘分区：[{mountPoint, device, fsType, total, used, usedPercent, own}]，own 是程序目录所在的分区，不留历史
	HostDisksAt            *gtime.Time // host_disks 的采集时间，从未采到时为空
}
