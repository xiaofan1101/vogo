package openapi

import (
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
)

func TestOpenAPIPermissionsAreExplicitAndSeparateFromAdminPermissions(t *testing.T) {
	for _, values := range [][]string{{"*"}, {"system:user:list"}, {"/api/v1/admin/user/list"}, {"openapi:unknown:read"}} {
		if ValidateOpenAPIPermissions(values) == nil {
			t.Fatalf("accepted undeclared API permission %v", values)
		}
	}
	if err := ValidateOpenAPIPermissions([]string{OpenAPIJobTrigger}); err != nil {
		t.Fatal(err)
	}
}

func TestOpenAPIRoleRevocationAndValidity(t *testing.T) {
	now := time.Now()
	role := openAPIRoleState{Id: 1, Status: 1, Permissions: []string{OpenAPIJobTrigger}}
	if !openAPIRoleAllows(role, OpenAPIJobTrigger, now) {
		t.Fatal("explicit active permission rejected")
	}
	if openAPIRoleAllows(role, "openapi:unknown:read", now) {
		t.Fatal("granted permission escalated to another API")
	}
	role.Status = 2
	if openAPIRoleAllows(role, OpenAPIJobTrigger, now) {
		t.Fatal("disabled role allowed")
	}
	role.Status = 1
	role.ValidUntil = gtime.NewFromTime(now.Add(-time.Second))
	if openAPIRoleAllows(role, OpenAPIJobTrigger, now) {
		t.Fatal("expired role allowed")
	}
	role.ValidUntil = nil
	role.ValidFrom = gtime.NewFromTime(now.Add(time.Second))
	if openAPIRoleAllows(role, OpenAPIJobTrigger, now) {
		t.Fatal("future role allowed")
	}
	if openAPIRoleAllows(openAPIRoleState{}, OpenAPIJobTrigger, now) {
		t.Fatal("missing role allowed")
	}
}
