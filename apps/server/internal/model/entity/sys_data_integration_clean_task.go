// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDataIntegrationCleanTask is the golang structure for table sys_data_integration_clean_task.
type SysDataIntegrationCleanTask struct {
	Id               int64       `json:"id"                 orm:"id"                 description:""`
	TenantId         string      `json:"tenant_id"          orm:"tenant_id"          description:""`
	SourceId         int64       `json:"source_id"          orm:"source_id"          description:""`
	Name             string      `json:"name"               orm:"name"               description:""`
	Code             string      `json:"code"               orm:"code"               description:""`
	EventType        string      `json:"event_type"         orm:"event_type"         description:""`
	Config           *gjson.Json `json:"config"             orm:"config"             description:""`
	CleanEnabled     bool        `json:"clean_enabled"      orm:"clean_enabled"      description:"是否启用数据清洗"`
	CleanConfig      *gjson.Json `json:"clean_config"       orm:"clean_config"       description:"数据清洗可视化配置"`
	CleanErrorPolicy string      `json:"clean_error_policy" orm:"clean_error_policy" description:"清洗失败策略: skip=记录失败并跳过 keep_raw=输出原始数据到下游 stop_task=停止任务"`
	DispatchConfig   *gjson.Json `json:"dispatch_config"    orm:"dispatch_config"    description:"清洗后多下游分发配置"`
	Status           int         `json:"status"             orm:"status"             description:""`
	Remark           string      `json:"remark"             orm:"remark"             description:""`
	CreatedBy        int64       `json:"created_by"         orm:"created_by"         description:""`
	UpdatedBy        int64       `json:"updated_by"         orm:"updated_by"         description:""`
	DeletedBy        int64       `json:"deleted_by"         orm:"deleted_by"         description:""`
	CreatedAt        *gtime.Time `json:"created_at"         orm:"created_at"         description:""`
	UpdatedAt        *gtime.Time `json:"updated_at"         orm:"updated_at"         description:""`
	DeletedAt        *gtime.Time `json:"deleted_at"         orm:"deleted_at"         description:""`
}
