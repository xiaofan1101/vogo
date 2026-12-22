package pgtest

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
)

func TestParsePostgresURL(t *testing.T) {
	node, err := parsePostgresURL("postgresql://ci_user:p%40ss@[2001:db8::1]:5544/vogo_deleted_test_%63i?sslmode=require")
	if err != nil {
		t.Fatal(err)
	}
	want := gdb.ConfigNode{
		Type:  "pgsql",
		Host:  "2001:db8::1",
		Port:  "5544",
		User:  "ci_user",
		Pass:  "p@ss",
		Name:  "vogo_deleted_test_ci",
		Extra: "sslmode=require",
	}
	if !reflect.DeepEqual(node, want) {
		t.Fatalf("parsed node = %#v, want %#v", node, want)
	}
}

func TestParsePostgresURLDefaultsPort(t *testing.T) {
	node, err := parsePostgresURL("postgres://postgres@127.0.0.1/vogo_deleted_test_ci")
	if err != nil {
		t.Fatal(err)
	}
	if node.Port != "5432" {
		t.Fatalf("port = %q, want 5432", node.Port)
	}
}

func TestPartitionCleanupConfinedToDisposableDatabase(t *testing.T) {
	const app = "postgres://vogo_app@localhost/vogo_deleted_test_ci?sslmode=disable"
	const owner = "postgres://owner@localhost:5432/vogo_deleted_test_ci?sslmode=disable"
	node, err := partitionCleanupNode(app, owner)
	if err != nil || node.User != "owner" || node.Name != "vogo_deleted_test_ci" {
		t.Fatalf("same test database refused: %v", err)
	}
	for _, pair := range [][2]string{
		{app, strings.Replace(owner, "localhost", "remote", 1)},
		{app, strings.Replace(owner, "5432", "5440", 1)},
		{app, strings.Replace(owner, "_ci", "_other", 1)},
		{app, owner + "&dbname=other"},
		{app + "&dbname=other", owner},
		{app, owner + "%20dbname%3Dother"},
		{strings.Replace(app, "vogo_deleted_test_ci", "vogo", 1), strings.Replace(owner, "vogo_deleted_test_ci", "vogo", 1)},
	} {
		if _, err := partitionCleanupNode(pair[0], pair[1]); err == nil {
			t.Fatal("accepted unsafe partition cleanup connection")
		}
	}
}

func TestParsePostgresURLRejectsInvalidInputWithoutLeakingSecret(t *testing.T) {
	const secret = "do-not-leak"
	tests := []string{
		"",
		"mysql://user:" + secret + "@127.0.0.1/vogo",
		"postgres://user:" + secret + "@/vogo",
		"postgres://user:" + secret + "@127.0.0.1",
		"postgres://user:" + secret + "@127.0.0.1:bad/vogo",
		"postgres://user:" + secret + "@127.0.0.1/vogo/other",
		"postgres://user:" + secret + "@127.0.0.1/vogo#fragment",
	}
	for _, raw := range tests {
		_, err := parsePostgresURL(raw)
		if err == nil {
			t.Fatalf("parsePostgresURL(%q) succeeded", raw)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaked DSN password: %v", err)
		}
	}
}

func TestConfigureGoFrameDefaultFromEnvIsDisabledByDefault(t *testing.T) {
	t.Setenv(RunDBTestsEnv, "")
	t.Setenv(PostgresDSNEnv, "postgres://ci:pass@127.0.0.1/vogo_deleted_test_ci")
	restore, err := ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if err = restore(); err != nil {
		t.Fatal(err)
	}
}

func TestConfigureGoFrameDefaultFromEnvRequiresDSNWhenEnabled(t *testing.T) {
	t.Setenv(RunDBTestsEnv, "1")
	t.Setenv(PostgresDSNEnv, "")
	_, err := ConfigureGoFrameDefaultFromEnv()
	if err == nil || !strings.Contains(err.Error(), PostgresDSNEnv) {
		t.Fatalf("error = %v, want missing %s error", err, PostgresDSNEnv)
	}
}

func TestInstallGoFrameDefaultRestoresAllConfig(t *testing.T) {
	original := cloneConfig(gdb.GetAllConfig())
	t.Cleanup(func() {
		if err := gdb.SetConfig(original); err != nil {
			t.Fatalf("restore original GoFrame config: %v", err)
		}
	})

	seed := gdb.Config{
		"default": {{Type: "pgsql", Host: "before", Port: "5432", Name: "before"}},
		"other":   {{Type: "pgsql", Host: "other", Port: "5432", Name: "other"}},
	}
	if err := gdb.SetConfig(cloneConfig(seed)); err != nil {
		t.Fatal(err)
	}

	restore, err := installGoFrameDefault("postgres://ci:pass@127.0.0.1:5544/vogo_deleted_test_ci?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	configured, err := gdb.GetConfigGroup(gdb.DefaultGroupName)
	if err != nil {
		t.Fatal(err)
	}
	if len(configured) != 1 || configured[0].Host != "127.0.0.1" || configured[0].Port != "5544" {
		t.Fatalf("configured default group = %#v", configured)
	}
	if other, err := gdb.GetConfigGroup("other"); err != nil || len(other) != 1 || other[0].Host != "other" {
		t.Fatalf("other group changed: group=%#v err=%v", other, err)
	}

	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if got := cloneConfig(gdb.GetAllConfig()); !reflect.DeepEqual(got, seed) {
		t.Fatalf("restored config = %#v, want %#v", got, seed)
	}
}

func TestDirectGoTestsRejectNonDisposableTargets(t *testing.T) {
	const base = "postgres://tester:fixture@127.0.0.1/"
	for _, suffix := range []string{"vogo", "vogo_deleted_test_sqlperf", "vogo_deleted_test_%73qlperf",
		"vogo_deleted_test_" + strings.Repeat("x", 46), "vogo_deleted_test_ci?dbname=other",
		"vogo_deleted_test_ci?sslmode=disable&sslmode=require", "vogo_deleted_test_ci?application_name=a%20dbname%3Dother"} {
		if restore, err := installGoFrameDefault(base + suffix); err == nil {
			_ = restore()
			t.Errorf("unexpectedly installed %q", suffix)
		}
	}
	if _, err := partitionCleanupNode(base+"vogo_deleted_test_sqlperf", base+"vogo_deleted_test_sqlperf"); err == nil {
		t.Error("accepted the persistent performance database for partition cleanup")
	}
}
