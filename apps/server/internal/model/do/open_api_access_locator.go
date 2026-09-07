// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// OpenApiAccessLocator is the golang structure of table open_api_access_locator for DAO operations like Where/Data.
type OpenApiAccessLocator struct {
	g.Meta    `orm:"table:open_api_access_locator, do:true"`
	KeyId     any         //
	Kind      any         //
	TenantId  any         //
	RecordId  any         // kind 指定的同租户主记录强引用；创建删除在同一事务，无外键
	CreatedAt *gtime.Time //
}
