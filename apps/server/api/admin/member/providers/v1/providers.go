package v1

import memberapi "vogo/api/admin/member"

type RevokeItem struct {
	ID       int64 `json:"id,string"`
	Attempts int   `json:"attempts"`
	// ErrorCode 是失败分类编码，Error 是按请求语言翻译的失败说明。
	ErrorCode string `json:"errorCode"`
	Error     string `json:"error"`
}

type Fields struct {
	memberapi.OAuthConfigBody
}
