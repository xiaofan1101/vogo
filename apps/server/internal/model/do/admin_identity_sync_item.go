// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentitySyncItem is the golang structure of table admin_identity_sync_item for DAO operations like Where/Data.
type AdminIdentitySyncItem struct {
	g.Meta     `orm:"table:admin_identity_sync_item, do:true"`
	Id         any         //
	TenantId   any         // 可信租户上下文，显式查询条件与强制 RLS 同时生效
	RunId      any         // 同租户同步批次强关系，随批次保留 30 天并分批清理
	ObjectType any         // user 后台账号或 department 部门
	ExternalId any         // 来源内稳定对象 ID，改名移动不改变绑定
	Name       any         // 显示名称
	Action     any         // create、update、revoke、conflict、skip
	Reason     any         // 脱敏后的冲突或状态原因
	TextParams *gjson.Json // reason 的参数：说明存翻译编码，读出时按查看人的语言渲染
	CreatedAt  *gtime.Time // 创建时间
}
