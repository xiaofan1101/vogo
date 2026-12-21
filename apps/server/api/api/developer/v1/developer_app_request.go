package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AppRequestReq struct {
	g.Meta   `path:"/developer/apps/request" method:"post" tags:"开发者中心" summary:"为应用申请接口；已驳回的应用重新提交" auth:"memberSession"`
	Id       int64    `json:"id" v:"required|min:1#common.id_required|common.id_required"`
	ApiCodes []string `json:"apiCodes" v:"max-length:20|foreach|max-length:128#openapi.api_codes_too_many||openapi.code_too_long"`
	Reason   string   `json:"reason" v:"max-length:500#openapi.app_text_too_long"`
}

type AppRequestRes struct{}
