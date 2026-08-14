package agentmanager

import (
	"reflect"
	"strings"
	"testing"
)

func TestConnectionListContract(t *testing.T) {
	field, ok := reflect.TypeOf(ConnectionListReq{}).FieldByName("Meta")
	if !ok {
		t.Fatal("ConnectionListReq must expose GoFrame Meta")
	}
	tag := string(field.Tag)
	for _, expected := range []string{`path:"/connections"`, `method:"get"`} {
		if !strings.Contains(tag, expected) {
			t.Fatalf("connection list meta must contain %s: %s", expected, tag)
		}
	}
	itemType := reflect.TypeOf(ConnectionItem{})
	for _, name := range []string{"AgentId", "AgentType", "EnvironmentId", "EnvironmentCode", "ProtocolVersion", "ServerNode", "CertificateFingerprint", "Channels"} {
		if _, ok = itemType.FieldByName(name); !ok {
			t.Fatalf("ConnectionItem must expose %s", name)
		}
	}
}
