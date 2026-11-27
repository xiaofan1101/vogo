package system

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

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
	Id     int64 `json:"id" v:"required|min:1"`
}
type IdentityDetailRes struct{ IdentitySourceItem }
type IdentityMetadataReq struct {
	g.Meta `path:"/identity-source/metadata" method:"get" tags:"身份源" summary:"下载 SAML SP 元数据（不包含私钥）"`
	Id     int64 `json:"id" v:"required|min:1"`
}
type IdentityMetadataRes struct {
	XML string `json:"xml"`
}

type IdentitySaveReq struct {
	g.Meta `path:"/identity-source/save" method:"post" tags:"身份源" summary:"保存身份源与角色映射"`
	IdentitySourceInput
}
type IdentitySaveRes struct {
	Id int64 `json:"id,string"`
}

// IdentityDeleteReq 删除停用且从未同步或绑定过数据的身份源。
type IdentityDeleteReq struct {
	g.Meta `path:"/identity-source/delete" method:"post" tags:"身份源" summary:"删除未使用的身份源"`
	Id     int64 `json:"id" v:"required|min:1"`
}
type IdentityDeleteRes struct{}

// IdentityStatusReq 在列表上启用或停用身份源；停用会使已签发的会话失效并收回目录授予的角色。
type IdentityStatusReq struct {
	g.Meta  `path:"/identity-source/status" method:"post" tags:"身份源" summary:"启用或停用身份源"`
	Id      int64 `json:"id" v:"required|min:1"`
	Version int64 `json:"version" v:"required|min:1"`
	Status  int   `json:"status" v:"required|in:1,2#身份源状态无效"`
}
type IdentityStatusRes struct{}
type IdentityTestReq struct {
	g.Meta   `path:"/identity-source/test" method:"post" tags:"身份源" summary:"检查协议配置、目录连接或 LDAP 账号" transaction:"service"`
	Id       int64  `json:"id" v:"required|min:1"`
	Username string `json:"username" v:"length:0,128"`
	Password string `json:"password" v:"length:0,1024"`
}
type IdentityTestRes struct {
	Message string `json:"message"`
}
type IdentityPreviewReq struct {
	g.Meta `path:"/identity-source/preview" method:"post" tags:"身份源" summary:"生成组织同步预览"`
	Id     int64 `json:"id" v:"required|min:1"`
}
type IdentityPreviewRes struct {
	Id int64 `json:"id,string"`
}
type IdentityApplyReq struct {
	g.Meta `path:"/identity-source/apply" method:"post" tags:"身份源" summary:"应用组织同步预览"`
	Id     int64 `json:"id" v:"required|min:1"`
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
	Id     int64 `json:"id" v:"required|min:1"`
	UserId int64 `json:"userId" v:"required|min:1"`
}
type IdentityBindRes struct{}
type IdentityRevokeReq struct {
	g.Meta `path:"/identity-source/revoke" method:"post" tags:"身份源" summary:"撤销身份绑定"`
	Id     int64 `json:"id" v:"required|min:1"`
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
	Subject     string `json:"subject" v:"max-length:512#稳定身份字段不能超过512个字符"`
	Username    string `json:"username" v:"max-length:512#用户名字段不能超过512个字符"`
	Name        string `json:"name" v:"max-length:512#姓名字段不能超过512个字符"`
	Email       string `json:"email" v:"max-length:512#邮箱字段不能超过512个字符"`
	Phone       string `json:"phone" v:"max-length:512#手机号字段不能超过512个字符"`
	Groups      string `json:"groups" v:"max-length:512#分组字段不能超过512个字符"`
	Active      string `json:"active" v:"max-length:512#启用状态字段不能超过512个字符"`
	ActiveValue string `json:"activeValue" v:"max-length:512#启用状态对应值不能超过512个字符"`
}
type IdentitySAMLConfig struct {
	SSOURL       string `json:"ssoUrl" v:"max-length:2048#IdP SSO 地址不能超过2048个字符"`
	ACSURL       string `json:"acsUrl" v:"max-length:2048#ACS 接收地址不能超过2048个字符"`
	IDPCert      string `json:"idpCert" v:"max-length:32768#IdP 签名证书不能超过32768个字符"`
	Certificate  string `json:"certificate" v:"max-length:32768#SP 证书不能超过32768个字符"`
	NameIDFormat string `json:"nameIdFormat" v:"max-length:64#NameID 格式不能超过64个字符"`
}
type IdentityFederationConfig struct {
	AuthorizationURL string                   `json:"authorizationUrl" v:"max-length:2048#授权地址不能超过2048个字符"`
	TokenURL         string                   `json:"tokenUrl" v:"max-length:2048#令牌地址不能超过2048个字符"`
	UserInfoURL      string                   `json:"userInfoUrl" v:"max-length:2048#用户信息地址不能超过2048个字符"`
	JWKSURL          string                   `json:"jwksUrl" v:"max-length:2048#JWKS 地址不能超过2048个字符"`
	TokenAuthMethod  string                   `json:"tokenAuthMethod" v:"max-length:32#客户端认证方式不能超过32个字符"`
	Scopes           []string                 `json:"scopes" v:"max-length:32|foreach|max-length:256#Scope 最多32个，每个不能超过256个字符"`
	Fields           IdentityFederationFields `json:"fields"`
	SAML             IdentitySAMLConfig       `json:"saml"`
}
type IdentityOrganizationMapping struct {
	ExternalID string `json:"externalId" v:"max-length:512#外部部门 ID不能超过512个字符"`
	DeptID     int64  `json:"deptId,string"`
}
type IdentityOrganizationConfig struct {
	Mode       string                        `json:"mode" v:"max-length:16#组织归属方式不能超过16个字符"`
	RootDeptID int64                         `json:"rootDeptId,string"`
	Mappings   []IdentityOrganizationMapping `json:"mappings" v:"max-length:20000#部门映射不能超过20000条"`
}
type IdentityConnectionConfig struct {
	Organization        *IdentityOrganizationConfig `json:"organization,omitempty" dc:"目录身份源必填，纯登录身份源不使用"`
	DepartmentAttribute string                      `json:"departmentAttribute" v:"max-length:128#部门属性名不能超过128个字符"`
	DepartmentValues    map[string]string           `json:"departmentValues,omitempty" v:"max-length:2000#LDAP 部门映射数量超过上限"`

	Federation *IdentityFederationConfig `json:"federation,omitempty"`

	Kind            string   `json:"kind" v:"max-length:16#身份源类型不能超过16个字符"`
	AppID           string   `json:"appId" v:"max-length:512#应用标识不能超过512个字符"`
	Secret          string   `json:"secret" v:"max-length:32768#应用密钥不能超过32768个字符"`
	CorpID          string   `json:"corpId" v:"max-length:512#企业标识不能超过512个字符"`
	AgentID         string   `json:"agentId" v:"max-length:512#应用 Agent ID不能超过512个字符"`
	RedirectURL     string   `json:"redirectUrl" v:"max-length:2048#回调地址不能超过2048个字符"`
	IssuerURL       string   `json:"issuerUrl" v:"max-length:2048#Issuer 地址不能超过2048个字符"`
	DirectoryAppID  string   `json:"directoryAppId" v:"max-length:512#目录应用标识不能超过512个字符"`
	DirectorySecret string   `json:"directorySecret" v:"max-length:32768#目录密钥不能超过32768个字符"`
	DirectoryUser   string   `json:"directoryUser" v:"max-length:512#目录账号不能超过512个字符"`
	LDAPURL         string   `json:"ldapUrl" v:"max-length:2048#LDAP 地址不能超过2048个字符"`
	TLSMode         string   `json:"tlsMode" v:"max-length:16#TLS 模式不能超过16个字符"`
	CAPEM           string   `json:"caPem" v:"max-length:32768#CA 证书不能超过32768个字符"`
	BindDN          string   `json:"bindDn" v:"max-length:1024#目录服务账号 DN不能超过1024个字符"`
	UserBase        string   `json:"userBase" v:"max-length:1024#用户查询范围不能超过1024个字符"`
	UserFilter      string   `json:"userFilter" v:"max-length:2048#登录过滤器不能超过2048个字符"`
	UserQuery       string   `json:"userQuery" v:"max-length:2048#用户查询条件不能超过2048个字符"`
	DeptBase        string   `json:"deptBase" v:"max-length:1024#部门查询范围不能超过1024个字符"`
	GroupBase       string   `json:"groupBase" v:"max-length:1024#分组查询范围不能超过1024个字符"`
	Flavor          string   `json:"flavor" v:"max-length:16#目录类型不能超过16个字符"`
	IDAttr          string   `json:"idAttr" v:"max-length:128#身份属性名不能超过128个字符"`
	LoginAttr       string   `json:"loginAttr" v:"max-length:128#登录属性名不能超过128个字符"`
	NameAttr        string   `json:"nameAttr" v:"max-length:128#姓名属性名不能超过128个字符"`
	EmailAttr       string   `json:"emailAttr" v:"max-length:128#邮箱属性名不能超过128个字符"`
	PhoneAttr       string   `json:"phoneAttr" v:"max-length:128#手机号属性名不能超过128个字符"`
	DisabledAttr    string   `json:"disabledAttr" v:"max-length:128#停用属性名不能超过128个字符"`
	DisabledValue   string   `json:"disabledValue" v:"max-length:512#停用属性值不能超过512个字符"`
	RootIDs         []string `json:"rootIds" v:"max-length:100|foreach|max-length:512#根部门最多100个，每个 ID 不能超过512个字符"`
	AllowedGroups   []string `json:"allowedGroups" v:"max-length:2000|foreach|max-length:512#准入组最多2000个，每个不能超过512个字符"`
}

type IdentityMapping struct {
	ID            int64  `json:"id,string"`
	ExternalGroup string `json:"externalGroup" v:"max-length:512#外部分组不能超过512个字符"`
	RoleId        int64  `json:"roleId,string"`
}
type IdentitySourceInput struct {
	Id               int64                    `json:"id,string"`
	Version          int64                    `json:"version"`
	Name             string                   `json:"name" v:"max-length:64#身份源名称不能超过64个字符"`
	Kind             string                   `json:"kind" v:"max-length:16#身份源类型不能超过16个字符"`
	Status           int                      `json:"status"`
	Config           IdentityConnectionConfig `json:"config"`
	AutoCreate       bool                     `json:"autoCreate"`
	SyncInterval     int                      `json:"syncInterval"`
	StaleSeconds     int                      `json:"staleSeconds"`
	MaxRevokePercent int                      `json:"maxRevokePercent"`
	Mappings         []IdentityMapping        `json:"mappings" v:"max-length:2000#角色映射不能超过2000条"`
}
type IdentitySourceItem struct {
	IdentitySourceInput
	HasSecret          bool        `json:"hasSecret"`
	HasDirectorySecret bool        `json:"hasDirectorySecret"`
	RootDeptId         int64       `json:"rootDeptId,string"`
	LastSyncAt         *gtime.Time `json:"lastSyncAt"`
	LastError          string      `json:"lastError"`
	BoundUsers         int         `json:"boundUsers"`
}
type IdentityQuery struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Keyword  string `json:"keyword" v:"max-length:100#关键字不能超过100个字符"`
	SourceId int64  `json:"sourceId,string"`
	RunId    int64  `json:"runId,string"`
	Status   string `json:"status" v:"max-length:32#状态不能超过32个字符"`
}
type IdentityAccount struct {
	EmployeeId    int64       `json:"employeeId,string"`
	Email         string      `json:"email,omitempty"`
	Phone         string      `json:"phone,omitempty"`
	DepartmentIDs []string    `json:"departmentIds,omitempty"`
	Id            int64       `json:"id,string"`
	SourceId      int64       `json:"sourceId,string"`
	UserId        int64       `json:"userId,string"`
	ExternalId    string      `json:"externalId"`
	Username      string      `json:"username"`
	DisplayName   string      `json:"displayName"`
	Status        string      `json:"status"`
	Reason        string      `json:"reason"`
	VerifiedAt    *gtime.Time `json:"verifiedAt"`
	ValidUntil    *gtime.Time `json:"validUntil"`
}
type IdentitySyncRun struct {
	Id            int64          `json:"id,string"`
	SourceId      int64          `json:"sourceId,string"`
	SourceVersion int64          `json:"sourceVersion"`
	Mode          string         `json:"mode"`
	Status        string         `json:"status"`
	ErrorMessage  string         `json:"errorMessage"`
	CreatedAt     *gtime.Time    `json:"createdAt"`
	FinishedAt    *gtime.Time    `json:"finishedAt"`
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
