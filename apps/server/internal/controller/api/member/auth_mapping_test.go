package member

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"vogo/internal/model"
)

func TestAuthMappingJSONContract(t *testing.T) {
	tests := []struct {
		name                  string
		output                any
		keys                  string
		nestedKey, nestedKeys string
	}{}
	options, _ := mapAuthOptions(&model.MemberAuthOptions{Providers: []model.MemberAuthProvider{{ID: 9007199254740993, MigrationUntil: "future"}}, AllowedPrefixes: []string{"+86"}}, nil)
	tests = append(tests, struct {
		name                  string
		output                any
		keys                  string
		nestedKey, nestedKeys string
	}{"options", options, "providers sms smsRegistration allowedPrefixes", "providers", "id provider mode scenes allowRegistration migrationUntil"})
	security, _ := mapAuthSecurity(&model.MemberSecurityInfo{PhoneID: 9007199254740993, Phone: "+86***1234", Identities: []model.MemberIdentityItem{{ID: 9007199254740993}}}, nil)
	tests = append(tests, struct {
		name                  string
		output                any
		keys                  string
		nestedKey, nestedKeys string
	}{"security", security, "hasLocalPassword phoneId phone identities", "identities", "id provider name status providerId available"})
	result, _ := mapAuthResult(&model.MemberAuthResult{Status: "authenticated", AccessToken: "test-token", TenantID: "t", MemberID: 9007199254740993, Username: "u", Nickname: "n", Grant: "g", FlowID: 9}, nil)
	tests = append(tests, struct {
		name                  string
		output                any
		keys                  string
		nestedKey, nestedKeys string
	}{"result", result, "status accessToken tenantId memberId username nickname grant flowId", "", ""})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := json.Marshal(tt.output)
			if err != nil {
				t.Fatal(err)
			}
			var object map[string]any
			if err = json.Unmarshal(raw, &object); err != nil {
				t.Fatal(err)
			}
			checkKeys(t, object, tt.keys)
			if tt.nestedKey != "" {
				checkKeys(t, object[tt.nestedKey].([]any)[0].(map[string]any), tt.nestedKeys)
			}
			if strings.Contains(string(raw), `:9007199254740993`) {
				t.Fatalf("identifier lost string contract: %s", raw)
			}
		})
	}
	// Optional credentials stay absent when a flow has not authenticated.
	empty, _ := mapAuthResult(&model.MemberAuthResult{Status: "registration_required"}, nil)
	raw, _ := json.Marshal(empty)
	if string(raw) != `{"status":"registration_required"}` {
		t.Fatalf("unexpected credential fields: %s", raw)
	}
}

func checkKeys(t *testing.T, object map[string]any, keys string) {
	t.Helper()
	want := map[string]bool{}
	for _, key := range strings.Fields(keys) {
		want[key] = true
	}
	got := map[string]bool{}
	for key := range object {
		got[key] = true
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("JSON keys: got %v, want %v", got, want)
	}
}

func TestAuthMappingNeverReturnsDataWithError(t *testing.T) {
	failure := errors.New("service failure")
	out, err := mapAuthResult(&model.MemberAuthResult{AccessToken: "must-not-escape"}, failure)
	if out != nil || err != failure {
		t.Fatal("failed service result exposed")
	}
	if out, err = mapAuthResult(nil, nil); out != nil || err != nil {
		t.Fatal("nil result changed")
	}
}
