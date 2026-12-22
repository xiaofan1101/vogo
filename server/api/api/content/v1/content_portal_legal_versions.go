package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type PortalLegalVersionsReq struct {
	g.Meta   `path:"/site/legal/versions" method:"get" tags:"官网" summary:"获取当前协议版本"`
	TenantId string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Host     string `json:"host" v:"max-length:255#content.host_too_long"`
}

// PortalLegalVersionsRes 是注册页展示同意选项时读取的协议版本，随注册请求原样提交。
type PortalLegalVersionsRes struct {
	TermsVersion   string `json:"termsVersion"`
	PrivacyVersion string `json:"privacyVersion"`
}
