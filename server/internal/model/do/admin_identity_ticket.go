// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentityTicket is the golang structure of table admin_identity_ticket for DAO operations like Where/Data.
type AdminIdentityTicket struct {
	g.Meta        `orm:"table:admin_identity_ticket, do:true"`
	Id            any         //
	TenantId      any         // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	SourceId      any         // 同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除
	SourceVersion any         // 本次身份验证或同步绑定的来源配置版本
	StateHash     any         // OAuth/OIDC state 或 SAML RelayState 的 SHA-256 摘要
	BrowserHash   any         // HttpOnly 浏览器 nonce 的 SHA-256 摘要
	Payload       *gjson.Json // SAML 已验证身份的加密临时快照；租户和票据 ID 绑定，OAuth/OIDC 留空，随票据消费或过期删除
	ExpiresAt     *gtime.Time // 浏览器登录请求截止时间，五分钟后失效
	CreatedAt     *gtime.Time // 创建时间
}
