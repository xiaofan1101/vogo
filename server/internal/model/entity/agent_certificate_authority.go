// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentCertificateAuthority is the golang structure for table agent_certificate_authority.
type AgentCertificateAuthority struct {
	Id                   int64       `json:"id"                     orm:"id"                     description:""`
	TenantId             string      `json:"tenant_id"              orm:"tenant_id"              description:""`
	RuntimeEnvironmentId int64       `json:"runtime_environment_id" orm:"runtime_environment_id" description:""`
	Name                 string      `json:"name"                   orm:"name"                   description:""`
	CertificatePem       string      `json:"certificate_pem"        orm:"certificate_pem"        description:""`
	PrivateKeyCiphertext *gjson.Json `json:"private_key_ciphertext" orm:"private_key_ciphertext" description:""`
	Fingerprint          string      `json:"fingerprint"            orm:"fingerprint"            description:""`
	SerialNumber         string      `json:"serial_number"          orm:"serial_number"          description:""`
	NotBefore            *gtime.Time `json:"not_before"             orm:"not_before"             description:""`
	NotAfter             *gtime.Time `json:"not_after"              orm:"not_after"              description:""`
	Status               string      `json:"status"                 orm:"status"                 description:""`
	CreatedBy            int64       `json:"created_by"             orm:"created_by"             description:""`
	UpdatedBy            int64       `json:"updated_by"             orm:"updated_by"             description:""`
	DeletedBy            int64       `json:"deleted_by"             orm:"deleted_by"             description:""`
	CreatedAt            *gtime.Time `json:"created_at"             orm:"created_at"             description:""`
	UpdatedAt            *gtime.Time `json:"updated_at"             orm:"updated_at"             description:""`
	DeletedAt            *gtime.Time `json:"deleted_at"             orm:"deleted_at"             description:""`
}
