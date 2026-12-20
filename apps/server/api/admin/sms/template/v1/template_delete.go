package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type DeleteReq struct {
	g.Meta `path:"/template/delete" method:"post" tags:"通知中心-短信" summary:"删除短信模板"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#sms.delete_ids_required|common.batch_limit"`
}

type DeleteRes struct{}
