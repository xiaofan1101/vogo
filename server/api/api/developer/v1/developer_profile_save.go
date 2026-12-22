package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ProfileSaveReq struct {
	g.Meta           `path:"/developer/profile/save" method:"post" tags:"开发者中心" summary:"填写或修改开发者资料并同意开发者协议" auth:"memberSession"`
	DisplayName      string `json:"displayName" v:"required|max-length:100#openapi.developer_name_required|openapi.developer_text_too_long"`
	ContactName      string `json:"contactName" v:"max-length:100#openapi.developer_text_too_long"`
	Website          string `json:"website" v:"max-length:255#openapi.developer_text_too_long"`
	Agreed           bool   `json:"agreed"`
	AgreementVersion string `json:"agreementVersion" v:"max-length:32#openapi.developer_agreement_outdated"`
}

type ProfileSaveRes struct{}
