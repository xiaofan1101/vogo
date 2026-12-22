// Package directory implements read-only enterprise authentication and directory adapters.
// It never persists credentials, grants application roles or writes to an upstream directory.
package directory

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// 这些错误的说明直接展示给用户，带客户端错误码，避免被统一换成“系统内部错误”。
var ErrCredentials = inputerror.New(consts.CodePasswordWrong, "directory.credentials_invalid")
var ErrUnavailable = inputerror.New(gcode.CodeInvalidOperation.Code(), "directory.unavailable")
var ErrIncomplete = inputerror.New(gcode.CodeInvalidOperation.Code(), "directory.incomplete")

const MaxObjects = 20000

type Config struct {
	Organization        *OrganizationConfig `json:"organization,omitempty"`
	DepartmentAttribute string              `json:"departmentAttribute"`
	DepartmentValues    map[string]string   `json:"departmentValues,omitempty"`
	Federation          *FederationConfig   `json:"federation,omitempty"`
	Kind                string              `json:"kind"`
	AppID               string              `json:"appId"`
	Secret              string              `json:"secret"`
	CorpID              string              `json:"corpId"`
	AgentID             string              `json:"agentId"`
	RedirectURL         string              `json:"redirectUrl"`
	IssuerURL           string              `json:"issuerUrl"`
	DirectoryAppID      string              `json:"directoryAppId"`
	DirectorySecret     string              `json:"directorySecret"`
	DirectoryUser       string              `json:"directoryUser"`
	LDAPURL             string              `json:"ldapUrl"`
	TLSMode             string              `json:"tlsMode"`
	CAPEM               string              `json:"caPem"`
	BindDN              string              `json:"bindDn"`
	UserBase            string              `json:"userBase"`
	UserFilter          string              `json:"userFilter"`
	UserQuery           string              `json:"userQuery"`
	DeptBase            string              `json:"deptBase"`
	GroupBase           string              `json:"groupBase"`
	Flavor              string              `json:"flavor"`
	IDAttr              string              `json:"idAttr"`
	LoginAttr           string              `json:"loginAttr"`
	NameAttr            string              `json:"nameAttr"`
	EmailAttr           string              `json:"emailAttr"`
	PhoneAttr           string              `json:"phoneAttr"`
	DisabledAttr        string              `json:"disabledAttr"`
	DisabledValue       string              `json:"disabledValue"`
	RootIDs             []string            `json:"rootIds"`
	AllowedGroups       []string            `json:"allowedGroups"`
	// Network 由服务端按平台系统配置填入，不随身份源配置保存，租户提交的配置也改不了它。
	Network Network `json:"-"`
}

// Network 是部署方允许身份源访问的内网地址，来自平台系统配置（系统配置 → 安全）。
type Network struct {
	// LDAPAddrs 是允许连接的 LDAP 服务器 host:port；没列出的 LDAP 地址一律不连。
	LDAPAddrs []string
	// HTTPOrigins 是允许访问的内网 HTTP 地址（scheme://host[:port]）；公网地址不用列。
	HTTPOrigins []string
}

type Department struct {
	ID       string `json:"id"`
	ParentID string `json:"parentId"`
	Name     string `json:"name"`
	Sort     int    `json:"sort"`
	Disabled bool   `json:"disabled,omitempty"`
}
type User struct {
	PrimaryDepartmentID     string          `json:"primaryDepartmentId,omitempty"`
	UnresolvedDepartmentIDs []string        `json:"unresolvedDepartmentIds,omitempty"`
	DepartmentValues        []string        `json:"departmentValues,omitempty"`
	SessionNotOnOrAfter     int64           `json:"sessionNotOnOrAfter,omitempty"`
	ID                      string          `json:"id"`
	Username                string          `json:"username"`
	Name                    string          `json:"name"`
	Email                   string          `json:"email"`
	Phone                   string          `json:"phone"`
	DN                      string          `json:"dn,omitempty"`
	Active                  bool            `json:"active"`
	DepartmentIDs           []string        `json:"departmentIds"`
	Groups                  []string        `json:"groups"`
	ProfileFields           map[string]bool `json:"profileFields,omitempty"`
}
type Snapshot struct {
	Departments []Department `json:"departments"`
	Users       []User       `json:"users"`
}

type Provider interface {
	Snapshot(context.Context) (Snapshot, error)
	User(context.Context, string) (User, error)
	Authenticate(context.Context, string, string) (User, error)
	Exchange(context.Context, string) (User, error)
}

// PasswordGate 在目录按用户名找到账号条目之后、校验密码之前调用，参数是条目（含稳定标识 ID）；返回错误时不再校验密码。
type PasswordGate func(User) error

// GatedPasswordAuthenticator 先查条目再校验密码的目录（LDAP/AD）能在校验密码之前交出条目，供调用方按稳定标识限流和锁定。
type GatedPasswordAuthenticator interface {
	AuthenticateWithGate(ctx context.Context, username, password string, gate PasswordGate) (User, error)
}

// AuthenticatePassword 校验目录账号密码；provider 支持时在校验密码之前调用 gate，不支持时 gate 不会被调用。
func AuthenticatePassword(ctx context.Context, provider Provider, username, password string, gate PasswordGate) (User, error) {
	if gated, ok := provider.(GatedPasswordAuthenticator); ok {
		return gated.AuthenticateWithGate(ctx, username, password, gate)
	}
	return provider.Authenticate(ctx, username, password)
}

func New(cfg Config) (Provider, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.Kind == "ldap" {
		return newLDAP(cfg), nil
	}
	if cfg.OIDC() || cfg.DataOnly() || cfg.LoginOnly() {
		return newEnterprise(cfg)
	}
	return newCloud(cfg), nil
}

func (c Config) Validate() error {
	if len(c.DepartmentValues) > 2000 {
		return inputerror.Invalid("identity.ldap_dept_mappings_too_many")
	}
	for value, id := range c.DepartmentValues {
		if value == "" || id == "" || len(value) > 450 || len(id) > 512 {
			return inputerror.Invalid("directory.ldap_dept_mapping_invalid")
		}
	}
	if c.Kind == "ldap" && c.DepartmentAttribute != "" && c.DeptBase == "" {
		return inputerror.Invalid("directory.ldap_dept_base_required")
	}

	if err := c.ValidateOrganization(); err != nil {
		return err
	}
	switch c.Kind {
	case "oauth2", "oidc", "saml":
		return c.validateFederation()
	case "okta", "authing", "entra", "google_workspace", "keycloak", "moka", "beisen":
		return c.validateEnterprise()
	case "ldap":
		u, e := url.Parse(c.LDAPURL)
		if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
			return inputerror.Invalid("directory.ldap_url_invalid")
		}
		if u.Scheme != "ldaps" && (u.Scheme != "ldap" || c.TLSMode != "starttls") {
			return inputerror.Invalid("directory.ldap_tls_required")
		}
		if c.BindDN == "" || c.Secret == "" || c.UserBase == "" || c.IDAttr == "" || c.LoginAttr == "" {
			return inputerror.Invalid("directory.ldap_bind_required")
		}
		if strings.Count(c.UserFilter, "{username}") != 1 {
			return inputerror.Invalid("directory.ldap_filter_placeholder_required", i18n.Params{"placeholder": "{username}"})
		}
		attribute := regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9;-]*$`)
		for _, name := range []string{c.IDAttr, c.LoginAttr, c.NameAttr, c.EmailAttr, c.PhoneAttr, c.DisabledAttr, c.DepartmentAttribute} {
			if name != "" && !attribute.MatchString(name) {
				return inputerror.Invalid("directory.ldap_attribute_invalid")
			}
		}
		if c.Flavor != "ad" && c.Flavor != "openldap" {
			return inputerror.Invalid("directory.ldap_flavor_required")
		}
		if c.Flavor == "openldap" && (c.DisabledAttr == "" || c.DisabledValue == "") {
			return inputerror.Invalid("directory.openldap_disabled_attr_required")
		}
	case "wecom", "feishu", "lark", "dingtalk":
		if (c.Kind != "wecom" && c.AppID == "") || c.Secret == "" {
			return inputerror.Invalid("directory.cloud_app_required")
		}
		if (c.Kind == "wecom" || c.Kind == "dingtalk") && c.CorpID == "" {
			return inputerror.Invalid("directory.corp_id_required")
		}
		if c.Kind == "wecom" && c.AgentID == "" {
			return inputerror.Invalid("directory.wecom_agent_id_required")
		}
		u, e := url.Parse(c.RedirectURL)
		if e != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || !strings.HasSuffix(u.Path, "/auth/identity-callback") {
			return inputerror.Invalid("directory.callback_url_invalid")
		}
		if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")) {
			return inputerror.Invalid("directory.callback_https_required")
		}
	default:
		return inputerror.Invalid("directory.kind_unsupported")
	}
	return nil
}

func (c Config) AuthorizationURL(state string) (string, error) {
	q := url.Values{"redirect_uri": {c.RedirectURL}, "state": {state}}
	switch c.Kind {
	case "feishu", "lark":
		q.Set("client_id", c.AppID)
		q.Set("response_type", "code")
		host := "accounts.feishu.cn"
		if c.Kind == "lark" {
			host = "accounts.larksuite.com"
		}
		return "https://" + host + "/open-apis/authen/v1/authorize?" + q.Encode(), nil
	case "dingtalk":
		q.Set("client_id", c.AppID)
		q.Set("response_type", "code")
		q.Set("scope", "openid")
		q.Set("prompt", "consent")
		q.Set("corpId", c.CorpID)
		return "https://login.dingtalk.com/oauth2/auth?" + q.Encode(), nil
	case "wecom":
		q.Set("appid", c.CorpID)
		q.Set("agentid", c.AgentID)
		return "https://open.work.weixin.qq.com/wwopen/sso/qrConnect?" + q.Encode(), nil
	default:
		return "", errors.New("该身份源不使用授权跳转登录")
	}
}

func (s Snapshot) Validate() error {
	if len(s.Departments)+len(s.Users) > MaxObjects {
		return ErrIncomplete
	}
	depts := map[string]Department{}
	for _, d := range s.Departments {
		if d.ID == "" || d.Name == "" || len(d.ID) > 512 || len([]rune(d.Name)) > 64 {
			return ErrIncomplete
		}
		if _, ok := depts[d.ID]; ok {
			return ErrIncomplete
		}
		depts[d.ID] = d
	}
	for _, d := range s.Departments {
		seen := map[string]bool{}
		id := d.ID
		for id != "" {
			if seen[id] || len(seen) > 64 {
				return ErrIncomplete
			}
			seen[id] = true
			current, ok := depts[id]
			if !ok {
				return ErrIncomplete
			}
			id = current.ParentID
		}
	}
	users := map[string]bool{}
	for _, u := range s.Users {
		if u.Validate() != nil || users[u.ID] {
			return ErrIncomplete
		}
		users[u.ID] = true
		for _, id := range u.DepartmentIDs {
			if _, ok := depts[id]; !ok {
				return gerror.Wrap(ErrIncomplete, "成员引用不可见部门")
			}
		}
	}
	return nil
}

func (u User) Validate() error {
	if len(u.DepartmentIDs)+len(u.UnresolvedDepartmentIDs) > 2000 || len(u.PrimaryDepartmentID) > 512 {
		return ErrIncomplete
	}
	for _, id := range append(append([]string{}, u.DepartmentIDs...), u.UnresolvedDepartmentIDs...) {
		if id == "" || len(id) > 512 {
			return ErrIncomplete
		}
	}
	if u.ID == "" || u.Username == "" || len(u.ID) > 512 || len([]rune(u.Username)) > 64 || len([]rune(u.Name)) > 64 || len([]rune(u.Email)) > 128 || len([]rune(u.Phone)) > 20 {
		return ErrIncomplete
	}
	return nil
}

func (u User) Eligible(c Config) bool {
	if !u.Active {
		return false
	}
	if len(c.AllowedGroups) == 0 {
		return true
	}
	for _, a := range c.AllowedGroups {
		for _, g := range u.Groups {
			if u.sameGroup(a, g) {
				return true
			}
		}
		for _, d := range u.DepartmentIDs {
			if a == "dept:"+d {
				return true
			}
		}
	}
	return false
}
