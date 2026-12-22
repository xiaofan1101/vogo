package agentmanager_test

import (
	"reflect"
	"strings"
	"testing"

	platformenvironmentv1 "vogo/api/admin/agentmanager/platformenvironment/v1"
)

func TestPlatformRuntimeEnvironmentRequestsRequireExplicitTenant(t *testing.T) {
	for _, req := range []any{
		platformenvironmentv1.GetListReq{},
		platformenvironmentv1.CreateReq{Fields: platformenvironmentv1.Fields{}},
		platformenvironmentv1.StatusReq{},
		platformenvironmentv1.DeleteReq{},
	} {
		field, ok := reflect.TypeOf(req).FieldByName("TenantId")
		if !ok {
			t.Fatalf("%T must expose tenantId", req)
		}
		if !strings.Contains(field.Tag.Get("v"), "required") {
			t.Fatalf("%T tenantId must be required", req)
		}
	}
}
