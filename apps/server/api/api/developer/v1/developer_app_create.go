package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type AppCreateReq struct {
	g.Meta      `rejectId:"true" path:"/developer/apps/create" method:"post" tags:"开发者中心" summary:"创建应用并申请接口，等待审批" auth:"memberSession"`
	Name        string   `json:"name" v:"required|max-length:100#openapi.app_name_required|openapi.app_name_too_long"`
	Description string   `json:"description" v:"max-length:500#openapi.app_text_too_long"`
	ApiCodes    []string `json:"apiCodes" v:"max-length:20|foreach|max-length:128#openapi.api_codes_too_many||openapi.code_too_long"`
	Reason      string   `json:"reason" v:"max-length:500#openapi.app_text_too_long"`
}

type AppCreateRes struct {
	Id int64 `json:"id,string"`
}
