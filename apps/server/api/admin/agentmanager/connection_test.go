package agentmanager_test

import (
	"reflect"
	"strings"
	"testing"

	connectionv1 "vogo/api/admin/agentmanager/connection/v1"
)

func TestConnectionListContract(t *testing.T) {
	field, ok := reflect.TypeOf(connectionv1.GetListReq{}).FieldByName("Meta")
	if !ok {
		t.Fatal("connectionv1.GetListReq must expose GoFrame Meta")
	}
	tag := string(field.Tag)
	for _, expected := range []string{`path:"/connections"`, `method:"get"`} {
		if !strings.Contains(tag, expected) {
			t.Fatalf("connection list meta must contain %s: %s", expected, tag)
		}
	}
	itemType := reflect.TypeOf(connectionv1.Item{})
	for _, name := range []string{"AgentId", "AgentType", "EnvironmentId", "EnvironmentCode", "ProtocolVersion", "ServerNode", "CertificateFingerprint", "Channels"} {
		if _, ok = itemType.FieldByName(name); !ok {
			t.Fatalf("connectionv1.Item must expose %s", name)
		}
	}
}
