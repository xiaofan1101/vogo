package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// SelectsReq 获取选项数据（表单组件/查询方式/字典类型等）
type SelectsReq struct {
	g.Meta `path:"/selects" method:"get" tags:"代码生成" summary:"获取选项数据"`
}

type SelectsRes struct {
	GenTypes    []SelectOption         `json:"genTypes"`
	FormModes   []SelectOption         `json:"formModes"`
	FormRoles   []SelectOption         `json:"formRoles"`
	QueryWheres []SelectOption         `json:"queryWheres"`
	TableAligns []SelectOption         `json:"tableAligns"`
	DictTypes   []SelectOption         `json:"dictTypes"`
	RefTables   []ReferenceTableOption `json:"refTables" dc:"字段配置「引用的表」能选的表：支持回收站的租户业务表，本表和「不是引用」由页面加上"`
}
