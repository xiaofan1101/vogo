package model

// OpenAPIPermission 是一个开放 API；ServiceName、Name 是按请求语言翻译或选好的名称。
type OpenAPIPermission struct {
	ServiceName string `json:"serviceName"`
	Registered  bool   `json:"registered"`
	Enabled     bool   `json:"enabled"`
	Code        string `json:"code"`
	Service     string `json:"service"`
	Name        string `json:"name"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	Credential  string `json:"credential"`
}

type OpenAPIScope struct {
	ConfigAppId         int64    `json:"configAppId,string"`
	ConfigEnvironmentId int64    `json:"configEnvironmentId,string"`
	NamespaceScopes     []string `json:"namespaceScopes"`
	JobId               int64    `json:"jobId,string"`
}

// OpenAPIScopeNames 是业务范围里各对象的名称，页面回显已选项用；对象已删除时为空。
type OpenAPIScopeNames struct {
	ConfigAppName         string `json:"configAppName"`
	ConfigEnvironmentName string `json:"configEnvironmentName"`
	JobName               string `json:"jobName"`
}

type OpenAPIRegistrationCreateInput struct {
	Code, Name, NameEn, AuthMode, Remark string
	Status                               int
	DeveloperVisible                     bool
	OpenAPIScope
}

type OpenAPIRegistrationUpdateInput struct {
	Id int64
	OpenAPIRegistrationCreateInput
}

type OpenAPIRegistrationItem struct {
	OpenAPIPermission
	// NameZh、NameEn 是登记的中英文名称原文（没有登记时是内置的默认名称），编辑时用；列表显示用按请求语言选好的 Name。
	NameZh           string `json:"nameZh"`
	NameEn           string `json:"nameEn"`
	Id               int64  `json:"id,string"`
	Status           int    `json:"status"`
	AuthMode         string `json:"authMode"`
	PublicKey        string `json:"publicKey"`
	DeveloperVisible bool   `json:"developerVisible"`
	Remark           string `json:"remark"`
	OpenAPIScope
	OpenAPIScopeNames
}

// OpenAPIAppListInput 是应用列表的筛选条件；Status 可以是 pending、active、disabled、rejected，或 requested（有待审批的授权申请）。
type OpenAPIAppListInput struct {
	Page, PageSize             int
	Keyword, Status, OwnerType string
}

// OpenAPIAppGrant 是应用的授权和限制：授权的接口、业务范围、IP 白名单、限流和配额。
type OpenAPIAppGrant struct {
	ApiCodes            []string `json:"apiCodes"`
	IpAllowlist         []string `json:"ipAllowlist"`
	IpAllowlistRequired bool     `json:"ipAllowlistRequired"`
	RateLimitPerMinute  int      `json:"rateLimitPerMinute"`
	DailyQuota          int64    `json:"dailyQuota"`
	OpenAPIScope
}

type OpenAPIAppItem struct {
	Id              int64    `json:"id,string"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	OwnerType       string   `json:"ownerType"`
	DeveloperId     int64    `json:"developerId,string"`
	DeveloperName   string   `json:"developerName"`
	Status          string   `json:"status"`
	PendingApiCodes []string `json:"pendingApiCodes"`
	PendingReason   string   `json:"pendingReason"`
	PendingAt       string   `json:"pendingAt"`
	ReviewRemark    string   `json:"reviewRemark"`
	ReviewedAt      string   `json:"reviewedAt"`
	ContactEmail    string   `json:"contactEmail"`
	ActiveTokens    int      `json:"activeTokens"`
	LastUsedAt      string   `json:"lastUsedAt"`
	Remark          string   `json:"remark"`
	CreatedAt       string   `json:"createdAt"`
	UpdatedAt       string   `json:"updatedAt"`
	OpenAPIAppGrant
	OpenAPIScopeNames
}

// OpenAPIDeveloperInfo 是应用详情里显示的开发者资料。
type OpenAPIDeveloperInfo struct {
	Id           int64  `json:"id,string"`
	MemberId     int64  `json:"memberId,string"`
	DisplayName  string `json:"displayName"`
	ContactName  string `json:"contactName"`
	ContactEmail string `json:"contactEmail"`
	Website      string `json:"website"`
	Status       int    `json:"status"`
	MemberActive bool   `json:"memberActive"`
}

type OpenAPIAppDetail struct {
	OpenAPIAppItem
	Developer *OpenAPIDeveloperInfo `json:"developer"`
}

type OpenAPIAppListOutput struct {
	Items        []OpenAPIAppItem
	Total        int
	PendingCount int
}

type OpenAPIAppCreateInput struct {
	Name, Description, ContactEmail, Remark, Status string
	OpenAPIAppGrant
}

type OpenAPIAppUpdateInput struct {
	Id                                      int64
	Name, Description, ContactEmail, Remark string
	OpenAPIAppGrant
}

// OpenAPIAppReviewInput 是审批开发者的应用申请或授权申请：批准时 Grant 是管理员定的授权和限制，驳回时 ReviewRemark 必填。
type OpenAPIAppReviewInput struct {
	Id           int64
	Approve      bool
	ReviewRemark string
	OpenAPIAppGrant
}

type OpenAPITokenItem struct {
	Id             int64  `json:"id,string"`
	AppId          int64  `json:"appId,string"`
	Name           string `json:"name"`
	TokenKey       string `json:"tokenKey"`
	Status         int    `json:"status"`
	State          string `json:"state"`
	ExpiresAt      string `json:"expiresAt"`
	LastUsedAt     string `json:"lastUsedAt"`
	CreatedAt      string `json:"createdAt"`
	IssuedByMember bool   `json:"issuedByMember"`
	Remark         string `json:"remark"`
}

type OpenAPITokenCreateInput struct {
	AppId                   int64
	Name, ExpiresAt, Remark string
}

// OpenAPITokenRotateInput 是轮换 Token：Grace 是旧 Token 的过渡期（none、1h、24h、7d、30d），ExpiresAt 是新 Token 的到期时间。
type OpenAPITokenRotateInput struct {
	Id               int64
	Grace, ExpiresAt string
}

type OpenAPIOption struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

// OpenAPIAccess is server-established identity; no HTTP input is decoded into it.
type OpenAPIAccess struct {
	TenantId, Code, Key            string
	RegistrationId, TokenId, AppId int64
	Public                         bool
	// ClientIP 是门禁识别到的来源 IP，业务事务里复核应用的 IP 白名单时用。
	ClientIP string
	// TenantInMaintenance 是租户在维护中：读请求照常，但不写令牌的最近使用时间、配置中心的客户端实例这些附带记录。
	TenantInMaintenance bool
	// RateLimitPerMinute、DailyQuota 是应用的每分钟额度和每日配额，门禁判断限流时用。
	RateLimitPerMinute int
	DailyQuota         int64
	OpenAPIScope
}

// OpenAPICallLogListInput 是调用日志的筛选条件；From、To 是带时区偏移的 RFC 3339，From 包含、To 不包含，都为空时查最近 24 小时。
// AppIds 不为空时只查这些应用（开发者只看自己的应用）。
type OpenAPICallLogListInput struct {
	Page, PageSize                                       int
	From, To, ApiCode, Result, Reason, ClientIP, TraceId string
	AppId                                                int64
	AppIds                                               []int64
}

type OpenAPICallLogItem struct {
	Id         int64  `json:"id,string"`
	AppId      int64  `json:"appId,string"`
	AppName    string `json:"appName"`
	TokenKey   string `json:"tokenKey"`
	ApiCode    string `json:"apiCode"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	ClientIp   string `json:"clientIp"`
	UserAgent  string `json:"userAgent"`
	HttpStatus int    `json:"httpStatus"`
	Result     string `json:"result"`
	Reason     string `json:"reason"`
	DurationMs int    `json:"durationMs"`
	TraceId    string `json:"traceId"`
	CreatedAt  string `json:"createdAt"`
}

type OpenAPICallLogListOutput struct {
	Items       []OpenAPICallLogItem
	Total       int
	TotalCapped bool
}

// OpenAPIUsageItem 是一个应用一个接口一天（UTC）的调用次数。
type OpenAPIUsageItem struct {
	StatDate      string `json:"statDate"`
	AppId         int64  `json:"appId,string"`
	ApiCode       string `json:"apiCode"`
	Total         int64  `json:"total"`
	Ok            int64  `json:"ok"`
	Denied        int64  `json:"denied"`
	Limited       int64  `json:"limited"`
	Error         int64  `json:"error"`
	AvgDurationMs int64  `json:"avgDurationMs"`
}

// OpenAPIDeveloperCaller 是开发者中心的调用人：已复核会话的租户会员。
type OpenAPIDeveloperCaller struct {
	TenantId      string
	MemberId      int64
	Email         string
	EmailVerified bool
}

// OpenAPIDeveloperProfile 是开发者中心里会员自己的开发者资料；Exists 为 false 表示还没成为开发者。
type OpenAPIDeveloperProfile struct {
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

type OpenAPIDeveloperProfileInput struct {
	DisplayName, ContactName, Website, AgreementVersion string
	Agreed                                              bool
}

type OpenAPIDeveloperAppInput struct {
	Name, Description, Reason string
	ApiCodes                  []string
}

type OpenAPIDeveloperAppUpdateInput struct {
	Id                int64
	Name, Description string
	IpAllowlist       []string
}

// OpenAPIDeveloperRequestInput 是开发者为应用申请接口：已驳回的应用重新提交，已启用的应用提交授权申请。
type OpenAPIDeveloperRequestInput struct {
	Id       int64
	ApiCodes []string
	Reason   string
}

// OpenAPIDocItem 是开发者门户里一个可申请接口的文档目录项。
type OpenAPIDocItem struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	ServiceName string `json:"serviceName"`
	Method      string `json:"method"`
	Path        string `json:"path"`
}

type OpenAPIDocDetail struct {
	OpenAPIDocItem
	Markdown string `json:"markdown"`
}
