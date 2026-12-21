// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiToken is the golang structure of table open_api_token for DAO operations like Where/Data.
type OpenApiToken struct {
	g.Meta          `orm:"table:open_api_token, do:true"`
	Id              any         //
	TenantId        any         //
	AppId           any         // 所属应用，同租户强引用；删除应用时同事务删除
	Name            any         //
	TokenKey        any         //
	SecretHash      any         // 高熵随机 Token 的 SHA-256 摘要，禁止向接口返回
	Status          any         //
	ExpiresAt       *gtime.Time //
	LastUsedAt      *gtime.Time //
	ExpiryReminded  any         // 已发的到期提醒档位：0 未提醒，30、7 为到期前天数
	Remark          any         //
	CreatedBy       any         // 操作人弱引用；允许系统值 0 或人员删除后失联
	CreatedByMember any         // 开发者签发时的会员 ID，弱引用；管理员签发时为 0
	UpdatedBy       any         // 最后操作人弱引用；允许系统值 0 或人员删除后失联
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
}
