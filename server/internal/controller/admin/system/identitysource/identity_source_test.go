package identitysource

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	identitysourcev1 "vogo/api/admin/system/identitysource/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
	"vogo/internal/library/directory"
	"vogo/internal/model"
)

func TestIdentityOrganizationConfigurationDTO(t *testing.T) {
	cfg := directory.Config{Organization: &directory.OrganizationConfig{Mode: "independent", Mappings: []directory.OrganizationMapping{}}}
	dto, err := adminsystemctrl.IdentityDTO[identitysourcev1.ConnectionConfig](cfg)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(dto)
	if err != nil {
		t.Fatal(err)
	}
	var decoded directory.Config
	if err = json.Unmarshal(raw, &decoded); err != nil || decoded.Organization == nil || decoded.Organization.Mappings == nil {
		t.Fatalf("directory organization shape lost on API response: %s, %v", raw, err)
	}
	dto, err = adminsystemctrl.IdentityDTO[identitysourcev1.ConnectionConfig](directory.Config{Kind: "oidc"})
	if err != nil || dto.Organization != nil {
		t.Fatalf("login-only source gained organization configuration: %+v, %v", dto, err)
	}
}

func TestIdentityTimesAreUTCRFC3339(t *testing.T) {
	at := gtime.NewFromTime(time.Date(2026, 12, 9, 11, 30, 47, 0, time.FixedZone("", 8*3600)))
	const want = "2026-12-09T03:30:47Z"
	source := model.IdentitySourceItem{IdentitySourceUpdateInput: model.IdentitySourceUpdateInput{Id: 7, IdentitySourceCreateInput: model.IdentitySourceCreateInput{Name: "corp"}}, LastSyncAt: at}
	list, err := identityListResponse([]model.IdentitySourceItem{source, {IdentitySourceUpdateInput: model.IdentitySourceUpdateInput{Id: 8, IdentitySourceCreateInput: model.IdentitySourceCreateInput{}}}}, 2)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := identityDetailResponse(source)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := identityAccountsResponse([]model.IdentityAccount{{Id: 3, VerifiedAt: at, ValidUntil: at}, {Id: 4}}, 2)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := identityRunsResponse([]model.IdentitySyncRun{{Id: 5, CreatedAt: at, FinishedAt: at}, {Id: 6, CreatedAt: at}}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if list.Items[0].Name != "corp" || detail.Id != 7 || accounts.Items[0].Id != 3 || runs.Items[0].Id != 5 {
		t.Fatalf("identity responses lost fields: %+v %+v %+v %+v", list.Items[0], detail, accounts.Items[0], runs.Items[0])
	}
	accountKeys := []string{"verifiedAt", "validUntil"}
	assertJSONTimes(t, "source", list.Items[0], []string{"lastSyncAt"}, want)
	assertJSONTimes(t, "source never synced", list.Items[1], []string{"lastSyncAt"}, "")
	assertJSONTimes(t, "source detail", detail, []string{"lastSyncAt"}, want)
	assertJSONTimes(t, "account", accounts.Items[0], accountKeys, want)
	assertJSONTimes(t, "account without times", accounts.Items[1], accountKeys, "")
	assertJSONTimes(t, "run", runs.Items[0], []string{"createdAt", "finishedAt"}, want)
	assertJSONTimes(t, "unfinished run", runs.Items[1], []string{"finishedAt"}, "")
}

// assertJSONTimes 把响应序列化成 JSON，检查给定字段都是 want（时间按 UTC 的 RFC 3339 返回，没有值时为空字符串）。
func assertJSONTimes(t *testing.T, name string, value any, keys []string, want string) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		if document[key] != want {
			t.Errorf("%s %s = %#v, want %q", name, key, document[key], want)
		}
	}
}
