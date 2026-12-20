package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OrganizationUnitsReq struct {
	g.Meta `path:"/identity-source/organization-units" method:"get" tags:"身份源" summary:"查看来源组织树与映射状态"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}

type OrganizationUnitsRes struct {
	Items []OrgUnit `json:"items"`
}
