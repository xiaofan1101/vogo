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
	Subject     string `json:"subject"`
	Username    string `json:"username"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	Groups      string `json:"groups"`
	Active      string `json:"active"`
	ActiveValue string `json:"activeValue"`
}
type IdentitySAMLConfig struct {
	SSOURL       string `json:"ssoUrl"`
	ACSURL       string `json:"acsUrl"`
	IDPCert      string `json:"idpCert"`
	Certificate  string `json:"certificate"`
	NameIDFormat string `json:"nameIdFormat"`
}
type IdentityFederationConfig struct {
	AuthorizationURL string                   `json:"authorizationUrl"`
	TokenURL         string                   `json:"tokenUrl"`
	UserInfoURL      string                   `json:"userInfoUrl"`
	JWKSURL          string                   `json:"jwksUrl"`
	TokenAuthMethod  string                   `json:"tokenAuthMethod"`
	Scopes           []string                 `json:"scopes"`
	Fields           IdentityFederationFields `json:"fields"`
	SAML             IdentitySAMLConfig       `json:"saml"`
}
type IdentityOrganizationMapping struct {
	ExternalID string `json:"externalId"`
	DeptID     int64  `json:"deptId,string"`
}
type IdentityOrganizationConfig struct {
	Mode       string                        `json:"mode"`
	RootDeptID int64                         `json:"rootDeptId,string"`
	Mappings   []IdentityOrganizationMapping `json:"mappings"`
}
type IdentityConnectionConfig struct {
	Organization        *IdentityOrganizationConfig `json:"organization,omitempty" dc:"目录身份源必填，纯登录身份源不使用"`
	DepartmentAttribute string                      `json:"departmentAttribute"`
	DepartmentValues    map[string]string           `json:"departmentValues,omitempty"`

	Federation *IdentityFederationConfig `json:"federation,omitempty"`

	Kind            string   `json:"kind"`
	AppID           string   `json:"appId"`
	Secret          string   `json:"secret"`
	CorpID          string   `json:"corpId"`
	AgentID         string   `json:"agentId"`
	RedirectURL     string   `json:"redirectUrl"`
	IssuerURL       string   `json:"issuerUrl"`
	DirectoryAppID  string   `json:"directoryAppId"`
	DirectorySecret string   `json:"directorySecret"`
	DirectoryUser   string   `json:"directoryUser"`
	LDAPURL         string   `json:"ldapUrl"`
	TLSMode         string   `json:"tlsMode"`
	CAPEM           string   `json:"caPem"`
	BindDN          string   `json:"bindDn"`
	UserBase        string   `json:"userBase"`
	UserFilter      string   `json:"userFilter"`
	UserQuery       string   `json:"userQuery"`
	DeptBase        string   `json:"deptBase"`
	GroupBase       string   `json:"groupBase"`
	Flavor          string   `json:"flavor"`
	IDAttr          string   `json:"idAttr"`
	LoginAttr       string   `json:"loginAttr"`
	NameAttr        string   `json:"nameAttr"`
	EmailAttr       string   `json:"emailAttr"`
	PhoneAttr       string   `json:"phoneAttr"`
	DisabledAttr    string   `json:"disabledAttr"`
	DisabledValue   string   `json:"disabledValue"`
	RootIDs         []string `json:"rootIds"`
	AllowedGroups   []string `json:"allowedGroups"`
}

type IdentityMapping struct {
	ID            int64  `json:"id,string"`
	ExternalGroup string `json:"externalGroup"`
	RoleId        int64  `json:"roleId,string"`
}
type IdentitySourceInput struct {
	Id               int64                    `json:"id,string"`
	Version          int64                    `json:"version"`
	Name             string                   `json:"name"`
	Kind             string                   `json:"kind"`
	Status           int                      `json:"status"`
	Config           IdentityConnectionConfig `json:"config"`
	AutoCreate       bool                     `json:"autoCreate"`
	SyncInterval     int                      `json:"syncInterval"`
	StaleSeconds     int                      `json:"staleSeconds"`
	MaxRevokePercent int                      `json:"maxRevokePercent"`
	Mappings         []IdentityMapping        `json:"mappings"`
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
	Keyword  string `json:"keyword"`
	SourceId int64  `json:"sourceId,string"`
	RunId    int64  `json:"runId,string"`
	Status   string `json:"status"`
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
