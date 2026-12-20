package apisweep

import (
	"net/http"
	"net/url"
	"strings"
)

// 身份源相关的地址：回调、ACS 的主机名必须是测试租户登记的域名（保存时按租户域名校验），协议用 https；
// IdP、目录服务器的地址只要格式合法，巡检里不会真的连过去。
const (
	sysIdentityCallbackURL   = "https://" + testTenantHost + "/auth/identity-callback"
	sysSAMLACSURL            = "https://" + testTenantHost + "/api/v1/admin/auth/identity/saml/acs"
	sysIdPBaseURL            = "https://idp.apisweep.example"
	sysIdentityBrowserCookie = "vogo_identity_browser"
	// 同步间隔、状态有效期、撤销阈值要在服务端允许的范围内（300~86400 秒、60~3600 秒、0~100%）。
	sysIdentitySyncInterval = 3600
	sysIdentityStaleSeconds = 600
	sysIdentityMaxRevoke    = 10
)

// sysSourceRef 是巡检建的一个身份源。
type sysSourceRef struct {
	id    string
	appID string // SAML 的 SP EntityID（服务端生成），签断言时 Audience 要填它
}

// 身份源按用途各建一个：
//   - oauth2：详情、编辑、测试连接、发起登录（授权地址在本地拼出，不连 IdP）；
//   - saml：元数据、ACS、回调登录、账号绑定和撤销（巡检自己当 IdP，用自己的证书签断言）；
//   - ldap、ldap_preview_*：组织单元、同步预览（预览只排队，不连目录）；
//   - toggle：改状态后删除（删除要求先停用）。
func sysIdentitySource(c *caseCtx, purpose string) *sysSourceRef {
	st := sysState(c)
	if src := st.sources[purpose]; src != nil {
		return src
	}
	var body map[string]any
	switch {
	case purpose == "saml":
		body = sysSAMLSourceBody(c, sysIdP(c).certPEM)
	case strings.HasPrefix(purpose, "ldap"):
		body = sysLDAPSourceBody()
	default:
		body = sysOAuth2SourceBody()
	}
	res := c.call("POST /admin/identity-source/create", c.env().tenant, request{body: body})
	src := &sysSourceRef{id: sysStr(sysData(res)["id"])}
	if purpose == "saml" {
		config, _ := sysIdentityDetail(c, src.id)["config"].(map[string]any)
		src.appID = sysStr(config["appId"])
	}
	st.sources[purpose] = src
	return src
}

func sysIdentityDetail(c *caseCtx, id string) map[string]any {
	return sysData(c.call("GET /admin/identity-source/detail", c.env().tenant, request{query: map[string]any{"id": id}}))
}

func sysIdentityLimits(body map[string]any) map[string]any {
	body["syncInterval"], body["staleSeconds"], body["maxRevokePercent"] = sysIdentitySyncInterval, sysIdentityStaleSeconds, sysIdentityMaxRevoke
	return body
}

// sysOAuth2SourceBody：OAuth 2.0 登录要写全授权、令牌、用户信息地址和主体字段（JSON 指针）。
func sysOAuth2SourceBody() map[string]any {
	return sysIdentityLimits(map[string]any{"name": sysUnique("巡检OAuth2"), "kind": "oauth2", "status": sysStatusEnabled, "config": map[string]any{
		"appId": "apisweep-client", "secret": sweepPassword, "redirectUrl": sysIdentityCallbackURL,
		"federation": map[string]any{"authorizationUrl": sysIdPBaseURL + "/authorize", "tokenUrl": sysIdPBaseURL + "/token",
			"userInfoUrl": sysIdPBaseURL + "/userinfo", "tokenAuthMethod": "client_secret_basic", "scopes": []any{"openid"},
			"fields": map[string]any{"subject": "/sub", "username": "/preferred_username"}},
	}})
}

// sysLDAPSourceBody：目录身份源要带组织设置（独立组织，不映射本地部门）；AD 不要求停用属性。
func sysLDAPSourceBody() map[string]any {
	return sysIdentityLimits(map[string]any{"name": sysUnique("巡检LDAP"), "kind": "ldap", "status": sysStatusEnabled, "config": map[string]any{
		"organization": map[string]any{"mode": "independent", "mappings": []any{}},
		"ldapUrl":      "ldaps://ldap.apisweep.example:636", "bindDn": "cn=apisweep,dc=example,dc=com", "secret": sweepPassword,
		"userBase": "ou=people,dc=example,dc=com", "userFilter": "(sAMAccountName={username})", "idAttr": "objectGUID",
		"loginAttr": "sAMAccountName", "flavor": "ad",
	}})
}

// sysSAMLSourceBody：IdP 证书用巡检自己生成的；SP 的密钥留空由服务端生成。开启自动建号：属于 sysSAMLGroup 的人
// 第一次登录时按映射建账号并授予巡检角色（自动建号要求同时配置准入组和角色映射）。
func sysSAMLSourceBody(c *caseCtx, idpCert string) map[string]any {
	return sysIdentityLimits(map[string]any{"name": sysUnique("巡检SAML"), "kind": "saml", "status": sysStatusEnabled, "autoCreate": true,
		"config": map[string]any{
			"redirectUrl": sysIdentityCallbackURL, "issuerUrl": sysSAMLIdPEntityID, "allowedGroups": []any{sysSAMLGroup},
			"federation": map[string]any{
				"saml":   map[string]any{"ssoUrl": sysIdPBaseURL + "/sso", "acsUrl": sysSAMLACSURL, "idpCert": idpCert, "nameIdFormat": "persistent"},
				"fields": map[string]any{"username": sysSAMLUsernameAttr, "name": sysSAMLNameAttr, "groups": sysSAMLGroupsAttr},
			},
		},
		"mappings": []any{map[string]any{"externalGroup": sysSAMLGroup, "roleId": sysCreateRole(c, "identity")}},
	})
}

// sysIdP 返回这一轮巡检的 SAML IdP；生成证书失败时返回空的 IdP，保存身份源和签断言会失败，在报告里看得到。
func sysIdP(c *caseCtx) *sysSAMLIdP {
	st := sysState(c)
	if st.idp == nil {
		st.idp = &sysSAMLIdP{}
		if idp, err := sysNewSAMLIdP(); err == nil {
			st.idp = idp
		}
	}
	return st.idp
}

// sysSAMLAuthorize 对 SAML 身份源发起一次企业登录，返回 RelayState（state）和下发到浏览器 Cookie 里的随机串。
func sysSAMLAuthorize(c *caseCtx) (state, browser string) {
	src := sysIdentitySource(c, "saml")
	res := c.call("POST /admin/auth/identity/authorize", c.env().tenantAn, request{body: map[string]any{"id": src.id}})
	if location, err := url.Parse(sysStr(sysData(res)["url"])); err == nil {
		state = location.Query().Get("RelayState")
	}
	for _, cookie := range (&http.Response{Header: res.Header}).Cookies() {
		if cookie.Name == sysIdentityBrowserCookie {
			browser = cookie.Value
		}
	}
	return state, browser
}

// sysSAMLACSBody 是 IdP 回传给 ACS 的表单：用巡检 IdP 的私钥签的断言，回应这次登录的 state。
func sysSAMLACSBody(c *caseCtx, state string) map[string]any {
	src := sysIdentitySource(c, "saml")
	response, _ := sysIdP(c).signedResponse(sysSAMLSP{appID: src.appID, acs: sysSAMLACSURL}, state)
	return map[string]any{"SAMLResponse": response, "RelayState": state}
}

// sysSAMLCallback 走完发起登录和 ACS，返回回调接口的请求：带上一次性 state 和发起登录时下发的浏览器 Cookie。
func sysSAMLCallback(c *caseCtx) request {
	state, browser := sysSAMLAuthorize(c)
	c.call("POST /admin/auth/identity/saml/acs", c.env().tenantAn, request{body: sysSAMLACSBody(c, state)})
	return request{body: map[string]any{"code": "saml", "state": state},
		header: map[string]string{"Cookie": sysIdentityBrowserCookie + "=" + browser}}
}

// sysSAMLAccount 返回 SAML 身份源下的一条外部身份绑定；还没有时先完整登录一次（自动建号并绑定）。
func sysSAMLAccount(c *caseCtx) map[string]any {
	st := sysState(c)
	if !st.samlDone {
		res := c.call("POST /admin/auth/identity/callback", c.env().tenantAn, sysSAMLCallback(c))
		st.samlDone = sysOK(res)
	}
	src := sysIdentitySource(c, "saml")
	list := c.call("GET /admin/identity-source/accounts", c.env().tenant, request{query: sysPage(map[string]any{"sourceId": src.id})})
	if items := sysItems(list); len(items) > 0 {
		return items[0]
	}
	return map[string]any{}
}

// sysToggleSource 返回改状态、删除用的身份源和它当前的版本号。
func sysToggleSource(c *caseCtx) (string, any, int) {
	src := sysIdentitySource(c, "toggle")
	detail := sysIdentityDetail(c, src.id)
	return src.id, detail["version"], sysInt(detail["status"])
}

func systemIdentityCases() map[string]caseFunc {
	return map[string]caseFunc{
		"GET /admin/identity-source/detail": func(c *caseCtx, req *request) {
			req.query["id"] = sysIdentitySource(c, "oauth2").id
		},
		"GET /admin/identity-source/metadata": func(c *caseCtx, req *request) {
			req.query["id"] = sysIdentitySource(c, "saml").id
		},
		"GET /admin/identity-source/organization-units": func(c *caseCtx, req *request) {
			req.query["id"] = sysIdentitySource(c, "ldap").id
		},
		// 先完整登录一次，让账号绑定列表里有数据。
		"GET /admin/identity-source/accounts": func(c *caseCtx, req *request) {
			sysSAMLAccount(c)
			req.query["sourceId"] = sysIdentitySource(c, "saml").id
		},
		"POST /admin/identity-source/create": writeSystemIdentitysourceCase,
		"POST /admin/identity-source/update": writeSystemIdentitysourceCase,
		"POST /admin/identity-source/test": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": sysIdentitySource(c, "oauth2").id}
		},
		// 同一个身份源已有排队的预览时不能再排，每种填法各用一个身份源。
		"POST /admin/identity-source/preview": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": sysIdentitySource(c, "ldap_preview_"+c.variant).id}
		},
		// 拿一份真实的（排队中的）预览去应用：预览要等后台任务连目录拉完快照才能应用，见 registerExpected。
		"POST /admin/identity-source/apply": func(c *caseCtx, req *request) {
			res := c.call("POST /admin/identity-source/preview", c.env().tenant, request{body: map[string]any{"id": sysIdentitySource(c, "ldap").id}})
			req.body = map[string]any{"id": sysData(res)["id"]}
		},
		"POST /admin/identity-source/status": func(c *caseCtx, req *request) {
			id, version, _ := sysToggleSource(c)
			req.body = map[string]any{"id": id, "version": version, "status": sysStatusDisabled}
		},
		// 删除要求身份源已停用：改状态那一步没停用时先停用。
		"POST /admin/identity-source/delete": func(c *caseCtx, req *request) {
			id, version, status := sysToggleSource(c)
			if status != sysStatusDisabled {
				c.call("POST /admin/identity-source/status", c.env().tenant, request{body: map[string]any{"id": id, "version": version, "status": sysStatusDisabled}})
			}
			req.body = map[string]any{"id": id}
		},
		// 把自动建号得到的账号重新准入到同一条外部身份上（人工绑定），再撤销这条绑定。
		"POST /admin/identity-source/bind": func(c *caseCtx, req *request) {
			account := sysSAMLAccount(c)
			req.body = map[string]any{"id": account["id"], "userId": account["userId"]}
		},
		"POST /admin/identity-source/revoke": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": sysSAMLAccount(c)["id"]}
		},
		"POST /admin/auth/identity/authorize": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": sysIdentitySource(c, "oauth2").id}
		},
		"POST /admin/auth/identity/saml/acs": func(c *caseCtx, req *request) {
			state, _ := sysSAMLAuthorize(c)
			req.body = sysSAMLACSBody(c, state)
		},
		"POST /admin/auth/identity/callback": func(c *caseCtx, req *request) {
			callback := sysSAMLCallback(c)
			req.body, req.header = callback.body, callback.header
		},
		"POST /admin/auth/identity/password": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": sysIdentitySource(c, "ldap").id, "username": "apisweep", "password": sweepPassword}
		},
	}
}

func writeSystemIdentitysourceCase(c *caseCtx, req *request) {
	body := sysOAuth2SourceBody()
	if c.variant == variantUpdate {
		src := sysIdentitySource(c, "oauth2")
		// 密钥留空表示沿用已保存的；版本号要和当前一致。
		body["id"], body["version"] = src.id, sysIdentityDetail(c, src.id)["version"]
		body["config"].(map[string]any)["secret"] = ""
	}
	req.body = body
}
