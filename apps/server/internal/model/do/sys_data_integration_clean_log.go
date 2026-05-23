// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysDataIntegrationCleanLog is the golang structure of table sys_data_integration_clean_log for DAO operations like Where/Data.
type SysDataIntegrationCleanLog struct {
	g.Meta         `orm:"table:sys_data_integration_clean_log, do:true"`
	Id             any         //
	TenantId       any         //
	SourceId       any         //
	SourceCode     any         //
	EventType      any         //
	Payload        *gjson.Json //
	Decision       any         //
	MatchedRuleIds *gjson.Json //
	Status         any         //
	Error          any         //
	CreatedAt      *gtime.Time //
}
