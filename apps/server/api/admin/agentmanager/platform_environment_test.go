package agentmanager

import (
	"reflect"
	"strings"
	"testing"
)

func TestPlatformRuntimeEnvironmentRequestsRequireExplicitTenant(t *testing.T) {
	for _, req := range []any{
		PlatformRuntimeEnvironmentListReq{},
		PlatformRuntimeEnvironmentSaveReq{},
		PlatformRuntimeEnvironmentStatusReq{},
		PlatformRuntimeEnvironmentDeleteReq{},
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
