package directory

import (
	"context"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

func TestSnapshotRejectsIncompleteIdentityAndOrganization(t *testing.T) {
	good := Snapshot{Departments: []Department{{ID: "root", Name: "企业"}, {ID: "child", ParentID: "root", Name: "研发"}}, Users: []User{{ID: "u1", Username: "alice", Name: "Alice", Active: true, DepartmentIDs: []string{"child"}}}}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Snapshot{
		{Departments: []Department{{ID: "a", ParentID: "b", Name: "A"}, {ID: "b", ParentID: "a", Name: "B"}}},
		{Departments: []Department{{ID: "a", ParentID: "missing", Name: "A"}}},
		{Users: []User{{ID: "same", Username: "one"}, {ID: "same", Username: "two"}}},
		{Users: []User{{ID: "u", Username: "one", DepartmentIDs: []string{"missing"}}}},
	} {
		if bad.Validate() == nil {
			t.Fatal("invalid snapshot accepted")
		}
	}
}

func TestAuthorizationURLUsesProviderAndEncodedState(t *testing.T) {
	for _, kind := range []string{"wecom", "feishu", "lark", "dingtalk"} {
		cfg := Config{Kind: kind, AppID: "app", CorpID: "corp", AgentID: "12", RedirectURL: "https://admin.example.com/admin/auth/identity-callback"}
		target, err := cfg.AuthorizationURL("state+&value")
		if err != nil || target == "" {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	if _, err := (Config{Kind: "other"}).AuthorizationURL("state"); err == nil {
		t.Fatal("unknown provider accepted")
	}
}

func TestConfigRejectsUnsafeConnectionAndLoginFilter(t *testing.T) {
	for _, cfg := range []Config{
		{Kind: "ldap", LDAPURL: "ldap://directory.example.com", TLSMode: "none"},
		{Kind: "ldap", LDAPURL: "ldaps://directory.example.com", UserBase: "dc=example,dc=com", UserFilter: "(uid=*)"},
		{Kind: "feishu", RedirectURL: "https://evil.example.com/callback#token"},
	} {
		cfg.Organization = &OrganizationConfig{Mode: "independent", Mappings: []OrganizationMapping{}}
		if cfg.Validate() == nil {
			t.Fatal("unsafe config accepted")
		}
	}
}

func TestDepartmentAdmissionRemainsSourceScoped(t *testing.T) {
	u := User{ID: "id", Active: true, DepartmentIDs: []string{"a"}}
	if !u.Eligible(Config{AllowedGroups: []string{"dept:a"}}) || u.Eligible(Config{AllowedGroups: []string{"dept:b"}}) {
		t.Fatal("department admission mismatch")
	}
}

// 配置校验返回按编码创建的报错：调用方原样返回，按请求语言渲染；登录过滤器提示里的 {username} 作参数原样代入。
func TestValidationErrorsAreKeyed(t *testing.T) {
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	independent := &OrganizationConfig{Mode: "independent", Mappings: []OrganizationMapping{}}
	cases := []struct {
		cfg         Config
		key, zh, en string
	}{
		{Config{Kind: "ldap"}, "directory.org_required", "目录身份源必须配置组织归属", "Directory identity sources require an organization setting."},
		{Config{Kind: "unknown", Organization: independent}, "directory.kind_unsupported", "不支持的身份源类型", "This identity source type is not supported."},
		{
			Config{Kind: "ldap", Organization: independent, LDAPURL: "ldaps://dir.example.com", BindDN: "cn=reader", Secret: "s", UserBase: "dc=example", IDAttr: "uid", LoginAttr: "uid", UserFilter: "(uid=alice)"},
			"directory.ldap_filter_placeholder_required", "登录过滤器必须包含一个 {username} 占位符", "The login filter must contain exactly one {username} placeholder.",
		},
	}
	for _, c := range cases {
		err := c.cfg.Validate()
		message, ok := inputerror.Message(err)
		if !ok || message.Key != c.key {
			t.Fatalf("%s: Validate() = %v, want key %s", c.cfg.Kind, err, c.key)
		}
		if err.Error() != c.zh {
			t.Errorf("%s: server log text = %q, want %q", c.key, err.Error(), c.zh)
		}
		if got := i18n.Render(english, message); got != c.en {
			t.Errorf("%s: English = %q, want %q", c.key, got, c.en)
		}
	}
}
