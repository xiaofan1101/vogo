// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentCertificateAuthority is the golang structure of table agent_certificate_authority for DAO operations like Where/Data.
type AgentCertificateAuthority struct {
	g.Meta               `orm:"table:agent_certificate_authority, do:true"`
	Id                   any         //
	TenantId             any         //
	RuntimeEnvironmentId any         //
	Name                 any         //
	CertificatePem       any         //
	PrivateKeyCiphertext *gjson.Json //
	Fingerprint          any         //
	SerialNumber         any         //
	NotBefore            *gtime.Time //
	NotAfter             *gtime.Time //
	Status               any         //
	CreatedBy            any         //
	UpdatedBy            any         //
	DeletedBy            any         //
	CreatedAt            *gtime.Time //
	UpdatedAt            *gtime.Time //
	DeletedAt            *gtime.Time //
}
