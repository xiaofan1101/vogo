package flowcenter

import (
	"github.com/gogf/gf/v2/frame/g"
)

type FlowDefinitionsReq struct {
	g.Meta `path:"/definitions" method:"get" tags:"流程中心" summary:"查询流程定义或获授权的发起目录"`
	Query
}
type FlowDefinitionsRes struct {
	Items []Definition `json:"items"`
	Total int          `json:"total"`
}
type FlowDefinitionReq struct {
	g.Meta `path:"/definitions/detail" method:"get" tags:"流程中心" summary:"查看草稿或不可变发布版本"`
	ID     int64 `json:"id" v:"required|min:1"`
	Launch bool  `json:"launch"`
}
type FlowDefinitionRes struct {
	Definition Definition `json:"definition"`
	Versions   []Version  `json:"versions"`
}
type FlowSaveDefinitionReq struct {
	g.Meta `path:"/definitions/save" method:"post" tags:"流程中心" summary:"保存流程草稿和发起角色授权"`
	DefinitionInput
}
type FlowSaveDefinitionRes struct {
	ID int64 `json:"id,string"`
}
type FlowPublishReq struct {
	g.Meta   `path:"/definitions/publish" method:"post" tags:"流程中心" summary:"校验并发布新的不可变流程版本"`
	ID       int64 `json:"id" v:"required|min:1"`
	Revision int   `json:"revision" v:"required|min:1"`
}
type FlowPublishRes struct{}
type FlowOptionsReq struct {
	g.Meta  `path:"/options" method:"get" tags:"流程中心" summary:"分页上限100的流程用户或角色选择器"`
	Kind    string `json:"kind" v:"in:users,roles"`
	Keyword string `json:"keyword" v:"max-length:128"`
}
type FlowOptionsRes struct {
	Items []Option `json:"items"`
}
type FlowInstancesReq struct {
	g.Meta `path:"/instances" method:"get" tags:"流程中心" summary:"按参与身份或部门数据范围查询流程"`
	Query
}
type FlowInstancesRes struct {
	Items []Instance `json:"items"`
	Total int        `json:"total"`
}
type FlowDetailReq struct {
	DetailPages
	g.Meta `path:"/instances/detail" method:"get" tags:"流程中心" summary:"查询实例表单快照和处理记录"`
	ID     int64 `json:"id" v:"required|min:1"`
}
type FlowDetailRes struct{ Detail }
type FlowStartReq struct {
	g.Meta `path:"/instances/start" method:"post" tags:"流程中心" summary:"按发起授权及发布版本幂等启动流程"`
	StartInput
}
type FlowStartRes struct {
	ID int64 `json:"id,string"`
}
type FlowActionReq struct {
	g.Meta `path:"/instances/action" method:"post" tags:"流程中心" summary:"按本人任务或专用管理权限办理流程"`
	ActionInput
}
type FlowActionRes struct{}
type FlowRuntimeReq struct {
	g.Meta `path:"/runtime" method:"get" tags:"流程中心" summary:"查询租户流程运行配置"`
}
type FlowRuntimeRes struct{ Runtime }
type FlowSaveRuntimeReq struct {
	g.Meta `path:"/runtime/save" method:"post" tags:"流程中心" summary:"并发安全地保存租户流程运行配置"`
	Runtime
}
type FlowSaveRuntimeRes struct{}
type FlowDelegationReq struct {
	g.Meta `path:"/delegation" method:"get" tags:"流程中心" summary:"查看本人的审批委托"`
}
type FlowDelegationRes struct{ Delegation }
type FlowSaveDelegationReq struct {
	g.Meta `path:"/delegation/save" method:"post" tags:"流程中心" summary:"设置本人的限时审批委托，不转移已有任务"`
	Delegation
}
type FlowSaveDelegationRes struct{}
type FlowHealthReq struct {
	g.Meta `path:"/health" method:"get" tags:"流程中心" summary:"分页检查定义或当前数据范围内的运行问题"`
	Query
}
type FlowHealthRes struct {
	Items []Issue `json:"items"`
	Total int     `json:"total"`
}
