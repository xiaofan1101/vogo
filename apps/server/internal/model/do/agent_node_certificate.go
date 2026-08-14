// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentNodeCertificate is the golang structure of table agent_node_certificate for DAO operations like Where/Data.
type AgentNodeCertificate struct {
	g.Meta                 `orm:"table:agent_node_certificate, do:true"`
	Id                     any         //
	TenantId               any         //
	RuntimeEnvironmentId   any         //
	NodeId                 any         //
	CertificateAuthorityId any         //
	CertificatePem         any         //
	Fingerprint            any         //
	SerialNumber           any         //
	NotBefore              *gtime.Time //
	NotAfter               *gtime.Time //
	Status                 any         //
	RevokedAt              *gtime.Time //
	CreatedBy              any         //
	UpdatedBy              any         //
	DeletedBy              any         //
	CreatedAt              *gtime.Time //
	UpdatedAt              *gtime.Time //
	DeletedAt              *gtime.Time //
}
