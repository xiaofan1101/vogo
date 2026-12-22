// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// FlowEvent is the golang structure of table flow_event for DAO operations like Where/Data.
type FlowEvent struct {
	g.Meta      `orm:"table:flow_event, do:true"`
	Id          any         //
	TenantId    any         //
	InstanceId  any         // 同租户强关系，写入时验证，随父记录清理
	TaskId      any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	ActorId     any         // 同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联
	ActorName   any         //
	Action      any         //
	Comment     any         //
	TextParams  *gjson.Json // comment 的参数：系统写的意见（流程阻塞原因等）存翻译编码，读出时按查看人的语言渲染；审批人填写的意见不用这一列
	RequestKey  any         //
	RequestHash any         //
	CreatedAt   *gtime.Time //
}
