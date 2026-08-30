package configcenter

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/model"
)

func TestValidateConfigCenterValue(t *testing.T) {
	tests := []struct {
		name      string
		valueType string
		value     string
		wantErr   bool
	}{
		{name: "string", valueType: "string", value: "hello"},
		{name: "number", valueType: "number", value: "12.5"},
		{name: "invalid number", valueType: "number", value: "twelve", wantErr: true},
		{name: "boolean", valueType: "boolean", value: "true"},
		{name: "invalid boolean", valueType: "boolean", value: "yes", wantErr: true},
		{name: "json", valueType: "json", value: `{"enabled":true}`},
		{name: "invalid json", valueType: "json", value: `{`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateConfigCenterValue(tt.valueType, tt.value)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateConfigCenterValue() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && gerror.Code(err).Code() != consts.CodeParamInvalid {
				t.Fatalf("validation error must be safe for the client, got code=%d error=%v", gerror.Code(err).Code(), err)
			}
		})
	}
}

func TestConfigCenterGrayRuleMatching(t *testing.T) {
	rule := configCenterGrayRule{
		IPs: []string{"10.0.0.8"},
		Labels: map[string][]string{
			"region":  {"ap-southeast-1", "ap-southeast-3"},
			"version": {"canary"},
		},
	}

	if !matchConfigCenterGrayRule(rule, "10.0.0.8", nil) {
		t.Fatal("explicit IP should match")
	}
	if !matchConfigCenterGrayRule(rule, "10.0.0.9", map[string]string{"region": "ap-southeast-1", "version": "canary"}) {
		t.Fatal("all configured labels should match")
	}
	if matchConfigCenterGrayRule(rule, "10.0.0.9", map[string]string{"region": "ap-southeast-1"}) {
		t.Fatal("partial labels must not match")
	}
}

func TestConfigCenterSnapshotMerge(t *testing.T) {
	base := configCenterSnapshot{
		"timeout": {Value: "1000", ValueType: "number"},
		"region":  {Value: "global", ValueType: "string"},
	}
	override := configCenterSnapshot{
		"timeout": {Value: "2000", ValueType: "number"},
	}

	merged := mergeConfigCenterSnapshots(base, override)
	if merged["timeout"].Value != "2000" || merged["region"].Value != "global" {
		t.Fatalf("unexpected merged snapshot: %#v", merged)
	}
	if base["timeout"].Value != "1000" {
		t.Fatal("merge must not mutate source snapshots")
	}
}

func TestConfigCenterAccessTokenRoundTrip(t *testing.T) {
	token, keyID, hash, err := newConfigCenterAccessToken()
	if err != nil {
		t.Fatal(err)
	}
	parsedKeyID, err := parseConfigCenterAccessToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if parsedKeyID != keyID {
		t.Fatalf("parsed key id = %q, want %q", parsedKeyID, keyID)
	}
	if !verifyConfigCenterAccessToken(token, hash) {
		t.Fatal("generated token should verify")
	}
	if verifyConfigCenterAccessToken(token+"x", hash) {
		t.Fatal("modified token must not verify")
	}
	if _, err = parseConfigCenterAccessToken("invalid"); gerror.Code(err).Code() != consts.CodeInvalidToken {
		t.Fatalf("invalid access token must use the client-safe invalid-token code, got %v", err)
	}
}

func TestConfigCenterSnapshotDiffMasksSecretsAndSortsKeys(t *testing.T) {
	oldSnapshot := configCenterSnapshot{
		"z-secret": {Value: "old", ValueType: "secret", Secret: true},
		"removed":  {Value: "1", ValueType: "number"},
	}
	newSnapshot := configCenterSnapshot{
		"added":    {Value: "true", ValueType: "boolean"},
		"z-secret": {Value: "new", ValueType: "secret", Secret: true},
	}

	diff := diffConfigCenterSnapshots(oldSnapshot, newSnapshot)
	if len(diff) != 3 {
		t.Fatalf("diff length = %d, want 3", len(diff))
	}
	if diff[0].Key != "added" || diff[1].Key != "removed" || diff[2].Key != "z-secret" {
		t.Fatalf("diff keys are not sorted: %#v", diff)
	}
	if diff[2].OldValue != maskedSecretValue || diff[2].NewValue != maskedSecretValue {
		t.Fatalf("secret values leaked in diff: %#v", diff[2])
	}
}

func TestConfigCenterSnapshotChecksumIsStable(t *testing.T) {
	first := configCenterSnapshot{
		"b": {Value: "2", ValueType: "number"},
		"a": {Value: "1", ValueType: "number"},
	}
	second := configCenterSnapshot{
		"a": {Value: "1", ValueType: "number"},
		"b": {Value: "2", ValueType: "number"},
	}

	firstChecksum, _, err := checksumConfigCenterSnapshot(first)
	if err != nil {
		t.Fatal(err)
	}
	secondChecksum, _, err := checksumConfigCenterSnapshot(second)
	if err != nil {
		t.Fatal(err)
	}
	if firstChecksum != secondChecksum {
		t.Fatalf("checksums differ: %s != %s", firstChecksum, secondChecksum)
	}
}

func TestClientDataCenterCandidatesPreferRequestedThenDefault(t *testing.T) {
	candidates := clientDataCenterCandidates(" ap-southeast-1 ")
	if len(candidates) != 2 || candidates[0] != "ap-southeast-1" || candidates[1] != "" {
		t.Fatalf("unexpected data center candidates: %#v", candidates)
	}
	defaultOnly := clientDataCenterCandidates("")
	if len(defaultOnly) != 1 || defaultOnly[0] != "" {
		t.Fatalf("unexpected default candidates: %#v", defaultOnly)
	}
}

func TestClientAppBindingIsCheckedBeforeConfigurationLookup(t *testing.T) {
	identity := model.ConfigCenterClientIdentity{AppCode: "order-service"}
	_, err := serviceInstance.clientConfigInTenant(context.Background(), nil, identity, model.ConfigCenterClientConfigInput{AppCode: "billing-service"})
	if err == nil {
		t.Fatal("mismatched app id must be rejected")
	}
}

func TestRenderClientRawConfig(t *testing.T) {
	properties, contentType, err := RenderClientRawConfig(&model.ConfigCenterClientConfigOutput{
		Format: "properties",
		Configurations: map[string]string{
			"b": "line\nnext",
			"a": "1=2",
		},
	}, "properties")
	if err != nil {
		t.Fatal(err)
	}
	if properties != "a=1\\=2\nb=line\\nnext\n" || contentType != "text/plain; charset=utf-8" {
		t.Fatalf("unexpected properties output: %q, %q", properties, contentType)
	}

	raw, contentType, err := RenderClientRawConfig(&model.ConfigCenterClientConfigOutput{
		Format:         "json",
		Configurations: map[string]string{"content": `{"enabled":true}`},
	}, "json")
	if err != nil {
		t.Fatal(err)
	}
	if raw != `{"enabled":true}` || contentType != "application/json; charset=utf-8" {
		t.Fatalf("unexpected json output: %q, %q", raw, contentType)
	}
}

func TestValidateItemForNamespaceRejectsEmptyXML(t *testing.T) {
	if err := validateItemForNamespace("xml", "content", "string", "", false, false); err == nil {
		t.Fatal("empty XML must be rejected")
	}
}
