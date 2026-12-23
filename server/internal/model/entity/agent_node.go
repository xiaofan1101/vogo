// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentNode is the golang structure for table agent_node.
type AgentNode struct {
	Id                     int64       `json:"id"                      orm:"id"                      description:""`
	TenantId               string      `json:"tenant_id"               orm:"tenant_id"               description:""`
	RuntimeEnvironmentId   int64       `json:"runtime_environment_id"  orm:"runtime_environment_id"  description:""`
	MachineId              string      `json:"machine_id"              orm:"machine_id"              description:"宿主机器稳定标识，同一机器上的不同 Agent 实例共享"`
	AgentType              string      `json:"agent_type"              orm:"agent_type"              description:""`
	AgentId                string      `json:"agent_id"                orm:"agent_id"                description:"具体 Agent 实例标识，同一机器可运行多个不同类型或同类型实例"`
	Name                   string      `json:"name"                    orm:"name"                    description:""`
	TokenId                string      `json:"token_id"                orm:"token_id"                description:""`
	SecretHash             string      `json:"secret_hash"             orm:"secret_hash"             description:"完整 Bearer token 的 SHA-256 哈希，不保存明文凭证"`
	Hostname               string      `json:"hostname"                orm:"hostname"                description:""`
	Ip                     string      `json:"ip"                      orm:"ip"                      description:""`
	Version                string      `json:"version"                 orm:"version"                 description:""`
	Os                     string      `json:"os"                      orm:"os"                      description:""`
	Arch                   string      `json:"arch"                    orm:"arch"                    description:""`
	Labels                 *gjson.Json `json:"labels"                  orm:"labels"                  description:""`
	Capabilities           *gjson.Json `json:"capabilities"            orm:"capabilities"            description:""`
	Scripts                *gjson.Json `json:"scripts"                 orm:"scripts"                 description:"Agent 注册时报的内置脚本说明（类型、名称、参数清单、内容摘要），只能按名称启动这些脚本"`
	TotalSlots             int         `json:"total_slots"             orm:"total_slots"             description:""`
	AvailableSlots         int         `json:"available_slots"         orm:"available_slots"         description:""`
	ConfigRevision         int64       `json:"config_revision"         orm:"config_revision"         description:""`
	Status                 string      `json:"status"                  orm:"status"                  description:""`
	DrainRequested         bool        `json:"drain_requested"         orm:"drain_requested"         description:"管理员要求排空；Agent 停机时自己报的排空只记在 status，重启后不保留"`
	RegisteredAt           *gtime.Time `json:"registered_at"           orm:"registered_at"           description:""`
	LastSeenAt             *gtime.Time `json:"last_seen_at"            orm:"last_seen_at"            description:""`
	CredentialExpiresAt    *gtime.Time `json:"credential_expires_at"   orm:"credential_expires_at"   description:""`
	CertificateFingerprint string      `json:"certificate_fingerprint" orm:"certificate_fingerprint" description:""`
	CreatedBy              int64       `json:"created_by"              orm:"created_by"              description:""`
	UpdatedBy              int64       `json:"updated_by"              orm:"updated_by"              description:""`
	DeletedBy              int64       `json:"deleted_by"              orm:"deleted_by"              description:""`
	CreatedAt              *gtime.Time `json:"created_at"              orm:"created_at"              description:""`
	UpdatedAt              *gtime.Time `json:"updated_at"              orm:"updated_at"              description:""`
	DeletedAt              *gtime.Time `json:"deleted_at"              orm:"deleted_at"              description:""`
	HostDisks              *gjson.Json `json:"host_disks"              orm:"host_disks"              description:"所在机器最近一次上报的磁盘分区：[{mountPoint, device, fsType, total, used, usedPercent, own}]，own 是程序目录所在的分区，不留历史"`
	HostDisksAt            *gtime.Time `json:"host_disks_at"           orm:"host_disks_at"           description:"host_disks 的采集时间，从未采到时为空"`
}
