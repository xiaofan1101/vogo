package system

import "github.com/gogf/gf/v2/frame/g"

type IdentityOrganizationUnitsReq struct {
	g.Meta `path:"/identity-source/organization-units" method:"get" tags:"身份源" summary:"查看来源组织树与映射状态"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}
type IdentityOrganizationUnitsRes struct {
	Items []IdentityOrgUnit `json:"items"`
}
type IdentityOrgUnit struct {
	ExternalId       string `json:"externalId"`
	ParentExternalId string `json:"parentExternalId"`
	ExternalName     string `json:"externalName"`
	DeptId           int64  `json:"deptId,string"`
	Status           string `json:"status"`
}
