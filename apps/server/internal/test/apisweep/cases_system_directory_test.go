package apisweep

import (
	"strconv"

	"vogo/internal/library/bizctx"
	systemconfig "vogo/internal/service/system/config"
	systemidentity "vogo/internal/service/system/identity"
	"vogo/internal/test/ldapfixture"
)

// 仅在一次性库放行本轮 LDAPS 监听地址。登录用的目录有角色映射，关联员工用的两个目录只同步人员。
func createLDAPSource(c *caseCtx, login bool) string {
	e := c.env()
	c.mustCall("POST /admin/config/security/settings", e.platform, request{body: map[string]any{"section": "network", "values": map[string]any{systemconfig.IdentityLDAPAllowedAddrsKey: e.ldap.Address}}})
	config := map[string]any{
		"organization": map[string]any{"mode": "independent", "mappings": []any{}},
		"ldapUrl":      "ldaps://" + e.ldap.Address, "caPem": e.ldap.CA, "flavor": "openldap",
		"bindDn": "cn=reader,dc=example", "secret": "reader-password", "userBase": "dc=example", "userFilter": "(uid={username})",
		"idAttr": "entryUUID", "loginAttr": "uid", "nameAttr": "cn", "disabledAttr": "employeeStatus", "disabledValue": "disabled",
	}
	body := sysIdentityLimits(map[string]any{"kind": "ldap", "name": sysUnique("巡检目录"), "status": sysStatusEnabled, "config": config})
	if login {
		config["allowedGroups"] = []string{ldapfixture.Group}
		body["autoCreate"] = true
		body["mappings"] = []any{map[string]any{"externalGroup": ldapfixture.Group, "roleId": sysCreateRole(c, "ldap")}}
	}
	created := c.mustCall("POST /admin/identity-source/create", e.tenant, request{body: body})
	return dataString(created, "id")
}

// 按正式工作器处理当前身份源一次，不轮询等待其他后台任务。
func previewLDAP(c *caseCtx) (string, string) {
	source := createLDAPSource(c, false)
	row := c.mustCall("POST /admin/identity-source/preview", c.env().tenant, request{body: map[string]any{"id": source}})
	id, err := strconv.ParseInt(source, 10, 64)
	if err != nil {
		c.s.t.Fatal(err)
	}
	ctx := bizctx.WithValues(c.s.t.Context(), bizctx.Values{TenantID: testTenant})
	if err = systemidentity.New().ProcessIdentitySync(ctx, id); err != nil {
		c.s.t.Fatal(err)
	}
	return source, dataString(row, "id")
}

func caseAssociateEmployees(c *caseCtx, req *request) {
	req.body = map[string]any{}
	for _, side := range []string{"from", "to"} {
		source, run := previewLDAP(c)
		c.mustCall("POST /admin/identity-source/apply", c.env().tenant, request{body: map[string]any{"id": run}})
		var id, version int64
		err := c.env().db.QueryRow(`SELECT e.id,e.version FROM shared.admin_employee e
   JOIN shared.admin_external_identity i ON i.tenant_id=e.tenant_id AND i.id=e.primary_identity_id
   WHERE i.tenant_id=$1 AND i.source_id=$2 AND i.external_id=$3`, testTenant, source, "stable-id").Scan(&id, &version)
		if err != nil {
			c.s.t.Fatal(err)
		}
		req.body[side+"Id"] = strconv.FormatInt(id, 10)
		req.body[side+"Version"] = version
	}
}
