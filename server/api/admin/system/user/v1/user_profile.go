package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ProfileReq struct {
	g.Meta `path:"/profile" method:"get" tags:"用户" summary:"获取当前用户资料"`
}

type ProfileRes struct {
	IdentitySourceId int64    `json:"identitySourceId,string"`
	UserId           int64    `json:"userId,string"`
	Username         string   `json:"username"`
	RealName         string   `json:"realName"`
	Email            string   `json:"email"`
	Phone            string   `json:"phone"`
	Gender           int      `json:"gender"`
	DeptName         string   `json:"deptName" dc:"所属部门，只读"`
	PostNames        []string `json:"postNames" dc:"岗位名称，只读"`
	RoleNames        []string `json:"roleNames" dc:"角色名称，只读"`
	LastLoginAt      string   `json:"lastLoginAt" dc:"最近一次登录成功的时间（UTC，RFC3339），从未登录为空"`
	CreatedAt        string   `json:"createdAt" dc:"账号创建时间（UTC，RFC3339）"`
}
