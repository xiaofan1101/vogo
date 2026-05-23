// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDataIntegrationCleanTask is the golang structure of table sys_data_integration_clean_task for DAO operations like Where/Data.
type SysDataIntegrationCleanTask struct {
	g.Meta           `orm:"table:sys_data_integration_clean_task, do:true"`
	Id               any         //
	TenantId         any         //
	SourceId         any         //
	Name             any         //
	Code             any         //
	EventType        any         //
	Config           *gjson.Json //
	CleanEnabled     any         // 是否启用数据清洗
	CleanConfig      *gjson.Json // 数据清洗可视化配置
	CleanErrorPolicy any         // 清洗失败策略: skip=记录失败并跳过 keep_raw=输出原始数据到下游 stop_task=停止任务
	DispatchConfig   *gjson.Json // 清洗后多下游分发配置
	Status           any         //
	Remark           any         //
	CreatedBy        any         //
	UpdatedBy        any         //
	DeletedBy        any         //
	CreatedAt        *gtime.Time //
	UpdatedAt        *gtime.Time //
	DeletedAt        *gtime.Time //
}
