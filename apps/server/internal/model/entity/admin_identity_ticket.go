// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentityTicket is the golang structure for table admin_identity_ticket.
type AdminIdentityTicket struct {
	Id            int64       `json:"id"             orm:"id"             description:""`
	TenantId      string      `json:"tenant_id"      orm:"tenant_id"      description:"可信租户上下文，显式查询条件与强制 RLS 同时生效"`
	SourceId      int64       `json:"source_id"      orm:"source_id"      description:"同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除"`
	SourceVersion int64       `json:"source_version" orm:"source_version" description:"本次身份验证或同步绑定的来源配置版本"`
	StateHash     string      `json:"state_hash"     orm:"state_hash"     description:"OAuth/OIDC state 或 SAML RelayState 的 SHA-256 摘要"`
	BrowserHash   string      `json:"browser_hash"   orm:"browser_hash"   description:"HttpOnly 浏览器 nonce 的 SHA-256 摘要"`
	Payload       *gjson.Json `json:"payload"        orm:"payload"        description:"SAML 已验证身份的加密临时快照；租户和票据 ID 绑定，OAuth/OIDC 留空，随票据消费或过期删除"`
	ExpiresAt     *gtime.Time `json:"expires_at"     orm:"expires_at"     description:"浏览器登录请求截止时间，五分钟后失效"`
	CreatedAt     *gtime.Time `json:"created_at"     orm:"created_at"     description:"创建时间"`
}
