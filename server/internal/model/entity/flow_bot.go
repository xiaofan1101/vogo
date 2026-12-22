// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowBot is the golang structure for table flow_bot.
type FlowBot struct {
	Id        int64       `json:"id"         orm:"id"         description:""`
	TenantId  string      `json:"tenant_id"  orm:"tenant_id"  description:""`
	Platform  string      `json:"platform"   orm:"platform"   description:""`
	Status    int         `json:"status"     orm:"status"     description:""`
	Settings  *gjson.Json `json:"settings"   orm:"settings"   description:"加密的机器人应用配置；密钥不回显"`
	CreatedBy int64       `json:"created_by" orm:"created_by" description:""`
	UpdatedBy int64       `json:"updated_by" orm:"updated_by" description:""`
	CreatedAt *gtime.Time `json:"created_at" orm:"created_at" description:""`
	UpdatedAt *gtime.Time `json:"updated_at" orm:"updated_at" description:""`
}
