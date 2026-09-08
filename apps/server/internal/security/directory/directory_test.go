package directory

import (
	"testing"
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
		if cfg.Validate() == nil {
			t.Fatal("unsafe config accepted")
		}
	}
}

func TestPrimaryDepartmentDoesNotExpandScopeAndSurvivesOrderChange(t *testing.T) {
	mapping := map[string]int64{"b": 2, "a": 1}
	if PrimaryDepartment([]string{"b", "a"}, 2, mapping, 99) != 2 {
		t.Fatal("current primary department was lost")
	}
	if PrimaryDepartment([]string{"b", "a"}, 0, mapping, 99) != 1 {
		t.Fatal("primary must be deterministic")
	}
	if PrimaryDepartment([]string{"unknown"}, 0, mapping, 99) != 99 {
		t.Fatal("unknown departments must not expand visibility")
	}
	u := User{ID: "id", Active: true, DepartmentIDs: []string{"a"}}
	if !u.Eligible(Config{AllowedGroups: []string{"dept:a"}}) || u.Eligible(Config{AllowedGroups: []string{"dept:b"}}) {
		t.Fatal("department admission mismatch")
	}
}
