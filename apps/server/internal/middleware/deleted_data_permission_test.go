package middleware

import (
	"context"
	"reflect"
	"sort"
	"testing"

	"vogo/internal/service"
)

func TestDeletedDataRoutePermissionCatalogMatchesResources(t *testing.T) {
	for _, test := range []struct{ method, path, action string }{
		{"GET", "/admin/deleted-data/list", "list"},
		{"POST", "/admin/deleted-data/preview", "list"},
		{"POST", "/admin/deleted-data/restore", "restore"},
		{"POST", "/admin/deleted-data/purge", "purge"},
	} {
		got, found := permissionCodesForRoute(test.method, test.path, false)
		if !found {
			t.Fatalf("missing permission rule for %s", test.path)
		}
		got = append([]string(nil), got...)
		want := service.DeletedDataPermissionCodes(test.action)
		sort.Strings(got)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s route permissions differ from registered resources", test.path)
		}
	}
}

func TestDeletedDataAuditingCannotBeDisabledByOptionalModules(t *testing.T) {
	if !isOperationLogModuleEnabled(context.Background(), "deleted-data") {
		t.Fatal("permission recovery and permanent deletion must be audited")
	}
}

func TestDeletedDataMutationCommitsBeforeSessionCacheCleanup(t *testing.T) {
	for _, action := range []string{"restore", "purge"} {
		if shouldUseTenantTransaction("POST", "/admin/deleted-data/"+action) {
			t.Fatalf("%s must own its tenant transaction so session cleanup follows commit", action)
		}
	}
}
