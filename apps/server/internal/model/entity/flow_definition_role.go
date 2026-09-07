// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

// FlowDefinitionRole is the golang structure for table flow_definition_role.
type FlowDefinitionRole struct {
	Id           int64  `json:"id"            orm:"id"            description:""`
	TenantId     string `json:"tenant_id"     orm:"tenant_id"     description:""`
	DefinitionId int64  `json:"definition_id" orm:"definition_id" description:"同租户强关系，写入时验证，随父记录清理"`
	RoleId       int64  `json:"role_id"       orm:"role_id"       description:"同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联"`
}
