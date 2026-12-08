package directory

import "testing"

func TestOrganizationConfigurationMustBeExplicit(t *testing.T) {
	if err := (OrganizationConfig{}).Validate(); err == nil {
		t.Fatal("missing organization mode silently became an independent organization")
	}
	if err := (OrganizationConfig{Mode: "independent", Mappings: []OrganizationMapping{}}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (Config{Kind: "ldap"}).ValidateOrganization(); err == nil {
		t.Fatal("directory source accepted a missing organization configuration")
	}
	if err := (Config{Kind: "oidc"}).ValidateOrganization(); err != nil {
		t.Fatal("login-only source unexpectedly requires organization configuration", err)
	}
	if err := (OrganizationConfig{Mode: "independent"}).Validate(); err == nil {
		t.Fatal("organization accepted an incomplete configuration shape")
	}
}

func TestEmployeePrimaryRequiresEvidence(t *testing.T) {
	cases := []struct {
		name   string
		u      User
		manual int64
		want   int64
		mode   string
	}{
		{"multi pending", User{DepartmentIDs: []string{"b", "a"}}, 0, 0, "pending"},
		{"upstream", User{DepartmentIDs: []string{"b", "a"}, PrimaryDepartmentID: "b"}, 0, 20, "upstream"},
		{"single", User{DepartmentIDs: []string{"a"}}, 0, 10, "single"},
		{"manual", User{DepartmentIDs: []string{"b", "a"}}, 20, 20, "manual"},
		{"removed manual", User{DepartmentIDs: []string{"a"}}, 20, 0, "pending"},
		{"invisible primary", User{DepartmentIDs: []string{"a"}, PrimaryDepartmentID: "hidden", UnresolvedDepartmentIDs: []string{"hidden"}}, 0, 0, "pending"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			id, mode := EmployeePrimary(c.u, c.manual, map[string]int64{"a": 10, "b": 20})
			if id != c.want || mode != c.mode {
				t.Fatalf("got %d/%s, want %d/%s", id, mode, c.want, c.mode)
			}
		})
	}
}

func TestLDAPExplicitDepartmentAttributeMapping(t *testing.T) {
	cfg := Config{DepartmentAttribute: "departmentNumber", DepartmentValues: map[string]string{"engineering": "d1", "support": "d2"}}
	u := User{DepartmentValues: []string{"support", "engineering", "unknown", "engineering"}}
	AssignDepartmentAttribute(&u, cfg, map[string]bool{"d1": true, "d2": true})
	if len(u.DepartmentIDs) != 2 || len(u.UnresolvedDepartmentIDs) != 1 {
		t.Fatalf("lost memberships: %+v", u)
	}
	if id, _ := EmployeePrimary(u, 0, map[string]int64{"d1": 1, "d2": 2}); id != 0 {
		t.Fatal("ambiguous primary guessed")
	}
}

func TestLarkPrimaryUsesFlagNotOrder(t *testing.T) {
	u := larkUser(object{"department_ids": []any{"a", "b"}, "orders": []any{map[string]any{"department_id": "a", "department_order": 0}, map[string]any{"department_id": "b", "is_primary_dept": true}}})
	if u.PrimaryDepartmentID != "b" {
		t.Fatal("explicit primary lost", u)
	}
}
