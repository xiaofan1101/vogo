// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberSmsChallenge is the golang structure for table tenant_member_sms_challenge.
type TenantMemberSmsChallenge struct {
	Id               int64       `json:"id"                orm:"id"                description:""`
	TenantId         string      `json:"tenant_id"         orm:"tenant_id"         description:"可信租户；ORM 显式携带并使用事务 RLS"`
	PhoneHash        string      `json:"phone_hash"        orm:"phone_hash"        description:""`
	KeyVersion       string      `json:"key_version"       orm:"key_version"       description:""`
	PhoneCipher      string      `json:"phone_cipher"      orm:"phone_cipher"      description:""`
	Purpose          string      `json:"purpose"           orm:"purpose"           description:""`
	Generation       int64       `json:"generation"        orm:"generation"        description:""`
	CodeMac          string      `json:"code_mac"          orm:"code_mac"          description:""`
	BrowserChallenge string      `json:"browser_challenge" orm:"browser_challenge" description:""`
	MemberId         int64       `json:"member_id"         orm:"member_id"         description:""`
	SessionVersion   int64       `json:"session_version"   orm:"session_version"   description:""`
	SessionHash      string      `json:"session_hash"      orm:"session_hash"      description:""`
	ConfigVersion    int64       `json:"config_version"    orm:"config_version"    description:""`
	Attempts         int         `json:"attempts"          orm:"attempts"          description:""`
	RequestId        string      `json:"request_id"        orm:"request_id"        description:""`
	SendLogId        int64       `json:"send_log_id"       orm:"send_log_id"       description:""`
	DeliveryStatus   string      `json:"delivery_status"   orm:"delivery_status"   description:""`
	Status           string      `json:"status"            orm:"status"            description:""`
	OperationHash    string      `json:"operation_hash"    orm:"operation_hash"    description:""`
	ExpiresAt        *gtime.Time `json:"expires_at"        orm:"expires_at"        description:""`
	ConsumedAt       *gtime.Time `json:"consumed_at"       orm:"consumed_at"       description:""`
	CreatedAt        *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
}
