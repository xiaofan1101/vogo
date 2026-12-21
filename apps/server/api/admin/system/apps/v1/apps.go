package v1

import (
	systemapi "vogo/api/admin/system"
)

// GrantInput 是应用的授权和限制：授权的接口、业务范围、IP 白名单、每分钟额度和每日配额。
type GrantInput struct {
	ApiCodes            []string `json:"apiCodes" v:"max-length:20|foreach|max-length:128#openapi.api_codes_too_many||openapi.code_too_long"`
	IpAllowlist         []string `json:"ipAllowlist" v:"max-length:50|foreach|max-length:64#openapi.ip_allowlist_too_many||openapi.ip_allowlist_entry_too_long"`
	IpAllowlistRequired bool     `json:"ipAllowlistRequired"`
	RateLimitPerMinute  int      `json:"rateLimitPerMinute" v:"between:0,6000#openapi.rate_limit_invalid"`
	DailyQuota          int64    `json:"dailyQuota" v:"between:0,8640000#openapi.daily_quota_invalid"`
	systemapi.OpenAPIScopeInput
}

// Fields 是新建、修改应用共用的字段。
type Fields struct {
	Name         string `json:"name" v:"required|max-length:100#openapi.app_name_required|openapi.app_name_too_long"`
	Description  string `json:"description" v:"max-length:500#openapi.app_text_too_long"`
	ContactEmail string `json:"contactEmail" v:"email|max-length:160#openapi.contact_email_invalid|openapi.contact_email_invalid"`
	Remark       string `json:"remark" v:"max-length:500#common.remark_too_long"`
	GrantInput
}

type Item struct {
	Id                  int64    `json:"id,string"`
	Name                string   `json:"name"`
	Description         string   `json:"description"`
	OwnerType           string   `json:"ownerType"`
	DeveloperId         int64    `json:"developerId,string"`
	DeveloperName       string   `json:"developerName"`
	Status              string   `json:"status"`
	ApiCodes            []string `json:"apiCodes"`
	IpAllowlist         []string `json:"ipAllowlist"`
	IpAllowlistRequired bool     `json:"ipAllowlistRequired"`
	RateLimitPerMinute  int      `json:"rateLimitPerMinute"`
	DailyQuota          int64    `json:"dailyQuota"`
	PendingApiCodes     []string `json:"pendingApiCodes"`
	PendingReason       string   `json:"pendingReason"`
	PendingAt           string   `json:"pendingAt"`
	ReviewRemark        string   `json:"reviewRemark"`
	ReviewedAt          string   `json:"reviewedAt"`
	ContactEmail        string   `json:"contactEmail"`
	ActiveTokens        int      `json:"activeTokens"`
	LastUsedAt          string   `json:"lastUsedAt"`
	Remark              string   `json:"remark"`
	CreatedAt           string   `json:"createdAt"`
	UpdatedAt           string   `json:"updatedAt"`
	systemapi.OpenAPIScope
	systemapi.OpenAPIScopeNames
}

type DeveloperInfo struct {
	Id           int64  `json:"id,string"`
	MemberId     int64  `json:"memberId,string"`
	DisplayName  string `json:"displayName"`
	ContactName  string `json:"contactName"`
	ContactEmail string `json:"contactEmail"`
	Website      string `json:"website"`
	Status       int    `json:"status"`
	MemberActive bool   `json:"memberActive"`
}
