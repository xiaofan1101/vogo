package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ProfileReq struct {
	g.Meta `path:"/developer/profile" method:"get" tags:"开发者中心" summary:"开发者资料和成为开发者需要的信息" auth:"memberSession"`
}

type ProfileRes struct {
	Exists                  bool   `json:"exists"`
	DisplayName             string `json:"displayName"`
	ContactName             string `json:"contactName"`
	Website                 string `json:"website"`
	Status                  int    `json:"status"`
	AgreementVersion        string `json:"agreementVersion"`
	CurrentAgreementVersion string `json:"currentAgreementVersion"`
	Email                   string `json:"email"`
	EmailVerified           bool   `json:"emailVerified"`
	MaxTokenDays            int    `json:"maxTokenDays"`
}
