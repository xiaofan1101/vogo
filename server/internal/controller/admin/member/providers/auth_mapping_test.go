package providers

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	memberapi "vogo/api/admin/member"
	providersv1 "vogo/api/admin/member/providers/v1"
	adminmemberctrl "vogo/internal/controller/admin/member"
	"vogo/internal/model"
)

func TestOAuthConfigContract(t *testing.T) {
	items := adminmemberctrl.MapOAuthItems([]model.MemberAuthConfigItem{{ID: 9007199254740993, PlatformAppID: 8, Provider: "apple", Scenes: []string{"web"}}})
	raw, err := json.Marshal(&memberapi.OAuthListRes{Items: items})
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Items []map[string]any `json:"items"`
	}
	if err = json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	want := strings.Fields("eventUrl primaryAppId id provider name mode platformAppId clientId callbackUrl teamId keyId subjectType status version configured allowRegistration primary migrationUntil scenes")
	if len(result.Items[0]) != len(want) {
		t.Fatalf("unexpected config fields: %s", raw)
	}
	for _, key := range want {
		if _, ok := result.Items[0][key]; !ok {
			t.Errorf("missing %s", key)
		}
	}
	if result.Items[0]["id"] != "9007199254740993" {
		t.Fatal("id must remain string")
	}
	if reflect.TypeOf(providersv1.HealthRes{}).PkgPath() == "vogo/internal/model" || reflect.TypeOf(items[0]).PkgPath() == "vogo/internal/model" {
		t.Fatal("API exposes internal model")
	}
	health, _ := mapOAuthHealth(&model.MemberAuthHealth{FailedRevocations: []model.MemberRevokeItem{{ID: 3, Attempts: 1, ErrorCode: "provider_error", Error: "failed"}}}, nil)
	raw, _ = json.Marshal(health)
	if string(raw) != `{"failedRevocations":[{"id":"3","attempts":1,"errorCode":"provider_error","error":"failed"}]}` {
		t.Fatalf("health contract: %s", raw)
	}
}
