package system

import "github.com/gogf/gf/v2/frame/g"

type IdentityListReq struct {
	g.Meta `path:"/identity-source/list" method:"get" tags:"身份源" summary:"身份源列表"`
	IdentityQuery
}
type IdentityListRes struct {
	Items []IdentitySourceItem `json:"items"`
	Total int                  `json:"total"`
}
type IdentityDetailReq struct {
	g.Meta `path:"/identity-source/detail" method:"get" tags:"身份源" summary:"身份源配置（密钥不回传）"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}
type IdentityDetailRes struct{ IdentitySourceItem }
type IdentityMetadataReq struct {
	g.Meta `path:"/identity-source/metadata" method:"get" tags:"身份源" summary:"下载 SAML SP 元数据（不包含私钥）"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}
type IdentityMetadataRes struct {
	XML string `json:"xml"`
}

type IdentitySaveReq struct {
	g.Meta           `path:"/identity-source/save" method:"post" tags:"身份源" summary:"保存身份源与角色映射"`
	OperatorPassword string `json:"operatorPassword" v:"max-length:128#auth.password_input_too_long"`
	IdentitySourceInput
}
type IdentitySaveRes struct {
	Id int64 `json:"id,string"`
}

// IdentityDeleteReq 删除停用且从未同步或绑定过数据的身份源。
type IdentityDeleteReq struct {
	g.Meta `path:"/identity-source/delete" method:"post" tags:"身份源" summary:"删除未使用的身份源"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}
type IdentityDeleteRes struct{}

// IdentityStatusReq 在列表上启用或停用身份源；停用会使已签发的会话失效并收回目录授予的角色。
type IdentityStatusReq struct {
	g.Meta           `path:"/identity-source/status" method:"post" tags:"身份源" summary:"启用或停用身份源"`
	OperatorPassword string `json:"operatorPassword" v:"max-length:128#auth.password_input_too_long"`
	Id               int64  `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
	Version          int64  `json:"version" v:"required|min:1#identity.version_required|identity.version_invalid"`
	Status           int    `json:"status" v:"required|in:1,2#identity.source_status_invalid|identity.source_status_invalid"`
}
type IdentityStatusRes struct{}
type IdentityTestReq struct {
	g.Meta   `path:"/identity-source/test" method:"post" tags:"身份源" summary:"检查协议配置、目录连接或 LDAP 账号" transaction:"service"`
	Id       int64  `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
	Username string `json:"username" v:"length:0,128#identity.test_username_too_long"`
	Password string `json:"password" v:"length:0,1024#identity.test_password_too_long"`
}
type IdentityTestRes struct {
	Message string `json:"message"`
}
type IdentityPreviewReq struct {
	g.Meta `path:"/identity-source/preview" method:"post" tags:"身份源" summary:"生成组织同步预览"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}
type IdentityPreviewRes struct {
	Id int64 `json:"id,string"`
}
type IdentityApplyReq struct {
	g.Meta `path:"/identity-source/apply" method:"post" tags:"身份源" summary:"应用组织同步预览"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}
type IdentityApplyRes struct{}
type IdentityAccountsReq struct {
	g.Meta `path:"/identity-source/accounts" method:"get" tags:"身份源" summary:"账号身份绑定列表"`
	IdentityQuery
}
type IdentityAccountsRes struct {
	Items []IdentityAccount `json:"items"`
	Total int               `json:"total"`
}
type IdentityBindReq struct {
	g.Meta `path:"/identity-source/bind" method:"post" tags:"身份源" summary:"人工绑定或重新准入后台账号"`
	Id     int64 `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
	UserId int64 `json:"userId" v:"required|min:1#identity.account_required|identity.account_required"`
}
type IdentityBindRes struct{}
type IdentityRevokeReq struct {
	g.Meta           `path:"/identity-source/revoke" method:"post" tags:"身份源" summary:"撤销身份绑定"`
	OperatorPassword string `json:"operatorPassword" v:"max-length:128#auth.password_input_too_long"`
	Id               int64  `json:"id" v:"required|min:1#identity.source_required|identity.source_required"`
}
type IdentityRevokeRes struct{}
type IdentityRunsReq struct {
	g.Meta `path:"/identity-source/runs" method:"get" tags:"身份源" summary:"同步记录"`
	IdentityQuery
}
type IdentityRunsRes struct {
	Items []IdentitySyncRun `json:"items"`
	Total int               `json:"total"`
}
type IdentityItemsReq struct {
	g.Meta `path:"/identity-source/items" method:"get" tags:"身份源" summary:"同步变更预览明细"`
	IdentityQuery
}
type IdentityItemsRes struct {
	Items []IdentitySyncItem `json:"items"`
	Total int                `json:"total"`
}

type IdentityFederationFields struct {
	Subject     string `json:"subject" v:"max-length:512#identity.field_subject_too_long"`
	Username    string `json:"username" v:"max-length:512#identity.field_username_too_long"`
	Name        string `json:"name" v:"max-length:512#identity.field_name_too_long"`
	Email       string `json:"email" v:"max-length:512#identity.field_email_too_long"`
	Phone       string `json:"phone" v:"max-length:512#identity.field_phone_too_long"`
	Groups      string `json:"groups" v:"max-length:512#identity.field_groups_too_long"`
	Active      string `json:"active" v:"max-length:512#identity.field_active_too_long"`
	ActiveValue string `json:"activeValue" v:"max-length:512#identity.field_active_value_too_long"`
}
type IdentitySAMLConfig struct {
	SSOURL       string `json:"ssoUrl" v:"max-length:2048#identity.saml_sso_url_too_long"`
	ACSURL       string `json:"acsUrl" v:"max-length:2048#identity.saml_acs_url_too_long"`
	IDPCert      string `json:"idpCert" v:"max-length:32768#identity.saml_idp_cert_too_long"`
	Certificate  string `json:"certificate" v:"max-length:32768#identity.saml_sp_cert_too_long"`
	NameIDFormat string `json:"nameIdFormat" v:"max-length:64#identity.saml_name_id_format_too_long"`
}
type IdentityFederationConfig struct {
	AuthorizationURL string                   `json:"authorizationUrl" v:"max-length:2048#identity.authorization_url_too_long"`
	TokenURL         string                   `json:"tokenUrl" v:"max-length:2048#identity.token_url_too_long"`
	UserInfoURL      string                   `json:"userInfoUrl" v:"max-length:2048#identity.user_info_url_too_long"`
	JWKSURL          string                   `json:"jwksUrl" v:"max-length:2048#identity.jwks_url_too_long"`
	TokenAuthMethod  string                   `json:"tokenAuthMethod" v:"max-length:32#identity.token_auth_method_too_long"`
	Scopes           []string                 `json:"scopes" v:"max-length:32|foreach|max-length:256#identity.scopes_invalid||identity.scopes_invalid"`
	Fields           IdentityFederationFields `json:"fields"`
	SAML             IdentitySAMLConfig       `json:"saml"`
}
type IdentityOrganizationMapping struct {
	ExternalID string `json:"externalId" v:"max-length:512#identity.external_dept_id_too_long"`
	DeptID     int64  `json:"deptId,string"`
}
type IdentityOrganizationConfig struct {
	Mode       string                        `json:"mode" v:"max-length:16#identity.org_mode_too_long"`
	RootDeptID int64                         `json:"rootDeptId,string"`
	Mappings   []IdentityOrganizationMapping `json:"mappings" v:"max-length:20000#identity.dept_mappings_too_many"`
}
type IdentityConnectionConfig struct {
	Organization        *IdentityOrganizationConfig `json:"organization,omitempty" dc:"目录身份源必填，纯登录身份源不使用"`
	DepartmentAttribute string                      `json:"departmentAttribute" v:"max-length:128#identity.dept_attr_too_long"`
	DepartmentValues    map[string]string           `json:"departmentValues,omitempty" v:"max-length:2000#identity.ldap_dept_mappings_too_many"`

	Federation *IdentityFederationConfig `json:"federation,omitempty"`

	Kind            string   `json:"kind" v:"max-length:16#identity.kind_too_long"`
	AppID           string   `json:"appId" v:"max-length:512#identity.app_id_too_long"`
	Secret          string   `json:"secret" v:"max-length:32768#identity.secret_too_long"`
	CorpID          string   `json:"corpId" v:"max-length:512#identity.corp_id_too_long"`
	AgentID         string   `json:"agentId" v:"max-length:512#identity.agent_id_too_long"`
	RedirectURL     string   `json:"redirectUrl" v:"max-length:2048#identity.redirect_url_too_long"`
	IssuerURL       string   `json:"issuerUrl" v:"max-length:2048#identity.issuer_url_too_long"`
	DirectoryAppID  string   `json:"directoryAppId" v:"max-length:512#identity.directory_app_id_too_long"`
	DirectorySecret string   `json:"directorySecret" v:"max-length:32768#identity.directory_secret_too_long"`
	DirectoryUser   string   `json:"directoryUser" v:"max-length:512#identity.directory_user_too_long"`
	LDAPURL         string   `json:"ldapUrl" v:"max-length:2048#identity.ldap_url_too_long"`
	TLSMode         string   `json:"tlsMode" v:"max-length:16#identity.tls_mode_too_long"`
	CAPEM           string   `json:"caPem" v:"max-length:32768#identity.ca_cert_too_long"`
	BindDN          string   `json:"bindDn" v:"max-length:1024#identity.bind_dn_too_long"`
	UserBase        string   `json:"userBase" v:"max-length:1024#identity.user_base_too_long"`
	UserFilter      string   `json:"userFilter" v:"max-length:2048#identity.user_filter_too_long"`
	UserQuery       string   `json:"userQuery" v:"max-length:2048#identity.user_query_too_long"`
	DeptBase        string   `json:"deptBase" v:"max-length:1024#identity.dept_base_too_long"`
	GroupBase       string   `json:"groupBase" v:"max-length:1024#identity.group_base_too_long"`
	Flavor          string   `json:"flavor" v:"max-length:16#identity.flavor_too_long"`
	IDAttr          string   `json:"idAttr" v:"max-length:128#identity.id_attr_too_long"`
	LoginAttr       string   `json:"loginAttr" v:"max-length:128#identity.login_attr_too_long"`
	NameAttr        string   `json:"nameAttr" v:"max-length:128#identity.name_attr_too_long"`
	EmailAttr       string   `json:"emailAttr" v:"max-length:128#identity.email_attr_too_long"`
	PhoneAttr       string   `json:"phoneAttr" v:"max-length:128#identity.phone_attr_too_long"`
	DisabledAttr    string   `json:"disabledAttr" v:"max-length:128#identity.disabled_attr_too_long"`
	DisabledValue   string   `json:"disabledValue" v:"max-length:512#identity.disabled_value_too_long"`
	RootIDs         []string `json:"rootIds" v:"max-length:100|foreach|max-length:512#identity.root_ids_invalid||identity.root_ids_invalid"`
	AllowedGroups   []string `json:"allowedGroups" v:"max-length:2000|foreach|max-length:512#identity.allowed_groups_invalid||identity.allowed_groups_invalid"`
}

type IdentityMapping struct {
	ID            int64  `json:"id,string"`
	ExternalGroup string `json:"externalGroup" v:"max-length:512#identity.external_group_too_long"`
	RoleId        int64  `json:"roleId,string"`
}
type IdentitySourceInput struct {
	Id               int64                    `json:"id,string"`
	Version          int64                    `json:"version"`
	Name             string                   `json:"name" v:"max-length:64#identity.source_name_too_long"`
	Kind             string                   `json:"kind" v:"max-length:16#identity.kind_too_long"`
	Status           int                      `json:"status"`
	Config           IdentityConnectionConfig `json:"config"`
	AutoCreate       bool                     `json:"autoCreate"`
	SyncInterval     int                      `json:"syncInterval"`
	StaleSeconds     int                      `json:"staleSeconds"`
	MaxRevokePercent int                      `json:"maxRevokePercent"`
	Mappings         []IdentityMapping        `json:"mappings" v:"max-length:2000#identity.role_mappings_too_many"`
}
type IdentitySourceItem struct {
	IdentitySourceInput
	HasSecret          bool   `json:"hasSecret"`
	HasDirectorySecret bool   `json:"hasDirectorySecret"`
	RootDeptId         int64  `json:"rootDeptId,string"`
	LastSyncAt         string `json:"lastSyncAt" dc:"最近成功应用完整快照的时间（UTC，RFC3339），从未同步为空"`
	LastError          string `json:"lastError"`
	BoundUsers         int    `json:"boundUsers"`
}
type IdentityQuery struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	SourceId int64  `json:"sourceId,string"`
	RunId    int64  `json:"runId,string"`
	Status   string `json:"status" v:"max-length:32#identity.query_status_too_long"`
}
type IdentityAccount struct {
	EmployeeId    int64    `json:"employeeId,string"`
	Email         string   `json:"email,omitempty"`
	Phone         string   `json:"phone,omitempty"`
	DepartmentIDs []string `json:"departmentIds,omitempty"`
	Id            int64    `json:"id,string"`
	SourceId      int64    `json:"sourceId,string"`
	UserId        int64    `json:"userId,string"`
	ExternalId    string   `json:"externalId"`
	Username      string   `json:"username"`
	DisplayName   string   `json:"displayName"`
	Status        string   `json:"status"`
	Reason        string   `json:"reason"`
	VerifiedAt    string   `json:"verifiedAt" dc:"最近成功确认准入的时间（UTC，RFC3339）"`
	ValidUntil    string   `json:"validUntil" dc:"目录身份状态验证结果截止时间（UTC，RFC3339）"`
}
type IdentitySyncRun struct {
	Id            int64          `json:"id,string"`
	SourceId      int64          `json:"sourceId,string"`
	SourceVersion int64          `json:"sourceVersion"`
	Mode          string         `json:"mode"`
	Status        string         `json:"status"`
	ErrorMessage  string         `json:"errorMessage"`
	CreatedAt     string         `json:"createdAt" dc:"创建时间（UTC，RFC3339）"`
	FinishedAt    string         `json:"finishedAt" dc:"结束时间（UTC，RFC3339），未结束为空"`
	Summary       map[string]any `json:"summary"`
}
type IdentitySyncItem struct {
	Id         int64  `json:"id,string"`
	ObjectType string `json:"objectType"`
	ExternalId string `json:"externalId"`
	Name       string `json:"name"`
	Action     string `json:"action"`
	Reason     string `json:"reason"`
}
