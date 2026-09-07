package fieldpolicy

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestResponseOmissionKeepsIdentityAndOtherResources(t *testing.T) {
	p := New([]string{"system:user.realName:hidden", "member:tenant-member.phone:readonly"})
	v, err := Redact(p, Route{Resource: "system:user", Outputs: map[string]string{"items[].realName": "system:user.realName", "items[].phone": "system:user.phone"}}, map[string]any{"items": []any{map[string]any{"id": "9007199254740993", "realName": "private", "phone": "123", "status": false}}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "private") || strings.Contains(string(b), "phone") || !strings.Contains(string(b), "9007199254740993") || !strings.Contains(string(b), `"status":false`) {
		t.Fatal(string(b))
	}
	if !p.CanView("member:tenant-member", "phone") {
		t.Fatal("same named fields crossed resources")
	}
}
func TestKeywordExcludesOnlyHiddenSources(t *testing.T) {
	ctx := With(context.Background(), New([]string{"cms:article.title:hidden"}), "cms:article")
	got := KeywordSQL(ctx, "(a.title ILIKE ? OR a.summary ILIKE ?)")
	if got != "(NULL ILIKE ? OR a.summary ILIKE ?)" {
		t.Fatal(got)
	}
}
func TestChangeComparisonDoesNotConfuseZeroOrMissing(t *testing.T) {
	for _, pair := range [][2]any{{json.Number("0"), int64(0)}, {nil, ""}, {"2026-09-07T00:00:00+08:00", "2026-09-06 16:00:00+00"}, {[]any{"12", "13"}, "12,13"}} {
		if !Equivalent(pair[0], pair[1]) {
			t.Fatalf("should equal %#v %#v", pair[0], pair[1])
		}
	}
	if Equivalent(false, true) || Equivalent(0, 1) {
		t.Fatal("changed value accepted")
	}
}
func TestRejectUnknownAndUnsupportedMode(t *testing.T) {
	for _, codes := range [][]string{{"system:user.passwordHash:editable"}, {"fake.fake:hidden"}, {"system:user.phone:hidden", "system:user.phone:editable"}} {
		if Validate(codes) == nil {
			t.Fatalf("accepted %v", codes)
		}
	}
	if err := Validate([]string{"system:user.email:hidden"}); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseHistoryCannotRevealHiddenConfiguration(t *testing.T) {
	p := New([]string{"config-center:item.value:hidden"})
	route := Catalog.Routes["GET /admin/config-center/releases/detail"]
	result, err := Redact(p, route, map[string]any{"release": map[string]any{"id": "42", "title": "release"}, "diff": []any{map[string]any{"key": "public-key", "oldValue": "private-before", "newValue": "private-after"}}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result)
	if strings.Contains(string(raw), "private-") || !strings.Contains(string(raw), "public-key") || !strings.Contains(string(raw), `"id":"42"`) {
		t.Fatal(string(raw))
	}
}

func TestAlternateBusinessViewsShareFieldRestrictions(t *testing.T) {
	for _, pair := range [][2]string{{"cms:article", "cms:doc"}, {"cms:category", "cms:doc-category"}} {
		field := "title"
		if strings.Contains(pair[0], "category") {
			field = "name"
		}
		p := New([]string{pair[0] + "." + field + ":hidden"})
		if p.CanView(pair[1], field) {
			t.Fatalf("alternate view bypass: %v", pair)
		}
	}
	for _, code := range []string{"job-center:job.enabled:hidden", "job-center:job.status:hidden"} {
		p := New([]string{code})
		if p.CanView("job-center:job", "status") || p.CanView("job-center:job", "enabled") {
			t.Fatal("status alias bypass")
		}
	}
}

func TestRoleWorkspaceAndAuditLabelsRespectSourceFields(t *testing.T) {
	p := New([]string{"system:role.name:hidden", "system:user.realName:hidden"})
	result, err := Redact(p, Catalog.Routes["GET /admin/role/workspace"], map[string]any{
		"role":  map[string]any{"id": "42", "name": "restricted role", "fieldPermissions": []string{}},
		"menus": []any{map[string]any{"id": "7", "name": "authority catalog"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result)
	if strings.Contains(string(raw), "restricted role") || !strings.Contains(string(raw), "authority catalog") {
		t.Fatal(string(raw))
	}
	if p.CanView("cms:article", "createdByName") || p.CanView("system:user", "updatedByName") {
		t.Fatal("audit display names disclosed a hidden source")
	}
	if Catalog.Routes["POST /admin/role/permissions"].Inputs["name"] != "system:role.name" {
		t.Fatal("workspace write bypassed ordinary role fields")
	}
}

func TestLegacyArrayFieldRestrictionsRemainEffective(t *testing.T) {
	for _, codes := range [][]string{
		{"system:dept..leader:hidden"},
		{"system:dept.leader:editable", "system:dept..leader:hidden"},
		{"system:dept..leader:hidden", "system:dept.leader:editable"},
	} {
		if err := Validate(codes); err != nil {
			t.Fatal(err)
		}
		p := New(codes)
		if p.CanView("system:dept", "leader") || p.CanEdit("system:dept", "leader") {
			t.Fatalf("legacy hidden restriction lost: %v", codes)
		}
		result, err := Redact(p, Catalog.Routes["GET /admin/dept/list"], []any{map[string]any{"id": "42", "leader": "private"}})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(result)
		if strings.Contains(string(raw), "private") || !strings.Contains(string(raw), "42") {
			t.Fatal(string(raw))
		}
	}
	p := New([]string{"system:dept..leader:readonly", "system:dept.leader:editable"})
	if !p.CanView("system:dept", "leader") || p.CanEdit("system:dept", "leader") {
		t.Fatal("legacy readonly restriction lost")
	}
	if Validate([]string{"system:user..phone:hidden"}) == nil {
		t.Fatal("accepted an unregistered alias")
	}
}

func TestNormalizeLegacyFieldCodesPreservesPatchSemantics(t *testing.T) {
	if NormalizeCodes(nil) != nil {
		t.Fatal("omitted permissions became an explicit reset")
	}
	if got := NormalizeCodes([]string{}); got == nil || len(got) != 0 {
		t.Fatal("explicit reset became omitted")
	}
	for legacy, canonical := range Catalog.FieldAliases {
		for _, mode := range []string{"hidden", "readonly"} {
			got := NormalizeCodes([]string{canonical + ":editable", legacy + ":" + mode})
			if !slices.Equal(got, []string{canonical + ":" + mode}) {
				t.Fatalf("restriction lost for %s: %v", legacy, got)
			}
			if err := Validate(got); err != nil {
				t.Fatalf("normalized restriction cannot be saved: %s: %v", legacy, err)
			}
		}
	}
	if Validate(NormalizeCodes([]string{"malformed", "unknown.field:hidden"})) == nil {
		t.Fatal("normalization silently discarded invalid codes")
	}
}
