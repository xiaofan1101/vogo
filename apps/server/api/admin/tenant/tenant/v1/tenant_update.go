package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"租户管理" summary:"修改租户"`
	Fields
	Id string `json:"id" v:"required|max-length:32#common.id_required|common.tenant_id_too_long" dc:"修改、重新开通时的原租户号"`
}

// UpdateRes 租户编辑响应。新增只把租户排进后台创建：返回租户号、只显示这一次的管理员初始密码和
// provisioning=true，建好后租户才出现在租户列表里；编辑时三项都不返回。
type UpdateRes struct {
	Id            string `json:"id,omitempty"`
	AdminPassword string `json:"adminPassword,omitempty"`
	Provisioning  bool   `json:"provisioning,omitempty"`
}
