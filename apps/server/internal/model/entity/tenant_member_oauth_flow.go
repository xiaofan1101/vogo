// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberOauthFlow is the golang structure for table tenant_member_oauth_flow.
type TenantMemberOauthFlow struct {
	Id                  int64       `json:"id"                   orm:"id"                   description:""`
	TenantId            string      `json:"tenant_id"            orm:"tenant_id"            description:"可信租户；ORM 显式携带并使用事务 RLS"`
	ProviderId          int64       `json:"provider_id"          orm:"provider_id"          description:""`
	ConfigVersion       int64       `json:"config_version"       orm:"config_version"       description:""`
	PlatformAppVersion  int64       `json:"platform_app_version" orm:"platform_app_version" description:""`
	StateHash           string      `json:"state_hash"           orm:"state_hash"           description:""`
	BrowserHash         string      `json:"browser_hash"         orm:"browser_hash"         description:""`
	CompletionChallenge string      `json:"completion_challenge" orm:"completion_challenge" description:""`
	EntryHash           string      `json:"entry_hash"           orm:"entry_hash"           description:""`
	ResultHash          string      `json:"result_hash"          orm:"result_hash"          description:""`
	Purpose             string      `json:"purpose"              orm:"purpose"              description:""`
	Scene               string      `json:"scene"                orm:"scene"                description:""`
	MemberId            int64       `json:"member_id"            orm:"member_id"            description:""`
	SessionVersion      int64       `json:"session_version"      orm:"session_version"      description:""`
	SessionHash         string      `json:"session_hash"         orm:"session_hash"         description:""`
	QrSessionId         int64       `json:"qr_session_id"        orm:"qr_session_id"        description:""`
	Origin              string      `json:"origin"               orm:"origin"               description:""`
	ReturnPath          string      `json:"return_path"          orm:"return_path"          description:""`
	Status              string      `json:"status"               orm:"status"               description:""`
	PrivateCipher       string      `json:"private_cipher"       orm:"private_cipher"       description:""`
	ExpiresAt           *gtime.Time `json:"expires_at"           orm:"expires_at"           description:""`
	ResultExpiresAt     *gtime.Time `json:"result_expires_at"    orm:"result_expires_at"    description:""`
	CreatedAt           *gtime.Time `json:"created_at"           orm:"created_at"           description:""`
}
