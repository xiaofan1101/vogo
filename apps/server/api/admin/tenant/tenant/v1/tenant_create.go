package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type CreateReq struct {
	g.Meta `rejectId:"true" path:"/create" method:"post" tags:"租户管理" summary:"新增租户"`
	Fields
}

// CreateRes 租户编辑响应。新增只把租户排进后台创建：返回租户号、只显示这一次的管理员初始密码和
// provisioning=true，建好后租户才出现在租户列表里；编辑时三项都不返回。
type CreateRes struct {
	Id            string `json:"id,omitempty"`
	AdminPassword string `json:"adminPassword,omitempty"`
	Provisioning  bool   `json:"provisioning,omitempty"`
}
