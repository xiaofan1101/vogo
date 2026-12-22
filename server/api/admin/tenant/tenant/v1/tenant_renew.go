package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// RenewReq 租户续费请求：直接给续费后的到期时间，要晚于当前到期时间（已过期或长期有效的晚于现在），
// 最多续到起算时刻 10 年后的当天。
type RenewReq struct {
	g.Meta   `path:"/renew" method:"post" tags:"租户管理" summary:"租户续费"`
	Id       string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	ExpireAt string `json:"expireAt" v:"required|max-length:40#tenant.renew_expire_at_required|tenant.expire_at_invalid" dc:"续费后的到期时间，带 Z 或时区偏移的 RFC 3339"`
	Remark   string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// RenewRes 租户续费响应
type RenewRes struct {
	ExpireAt string `json:"expireAt"`
}
