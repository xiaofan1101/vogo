// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminIdentitySyncItem is the golang structure for table admin_identity_sync_item.
type AdminIdentitySyncItem struct {
	Id         int64       `json:"id"          orm:"id"          description:""`
	TenantId   string      `json:"tenant_id"   orm:"tenant_id"   description:"可信租户上下文，显式查询条件与强制 RLS 同时生效"`
	RunId      int64       `json:"run_id"      orm:"run_id"      description:"同租户同步批次强关系，随批次保留 30 天并分批清理"`
	ObjectType string      `json:"object_type" orm:"object_type" description:"user 后台账号或 department 部门"`
	ExternalId string      `json:"external_id" orm:"external_id" description:"来源内稳定对象 ID，改名移动不改变绑定"`
	Name       string      `json:"name"        orm:"name"        description:"显示名称"`
	Action     string      `json:"action"      orm:"action"      description:"create、update、revoke、conflict、skip"`
	Reason     string      `json:"reason"      orm:"reason"      description:"脱敏后的冲突或状态原因"`
	TextParams *gjson.Json `json:"text_params" orm:"text_params" description:"reason 的参数：说明存翻译编码，读出时按查看人的语言渲染"`
	CreatedAt  *gtime.Time `json:"created_at"  orm:"created_at"  description:"创建时间"`
}
