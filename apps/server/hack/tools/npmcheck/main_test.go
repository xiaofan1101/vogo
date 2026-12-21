package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestVersionIntervals(t *testing.T) {
	r := affectedRange{Type: "SEMVER", Events: []event{{Introduced: "0"}, {Fixed: "1.2.0"}, {Introduced: "2.0.0"}, {LastAffected: "2.1.1"}}}
	for v, want := range map[string]bool{"0.9.0": true, "1.2.0-beta.1": true, "1.2.0": false, "1.9.0": false, "2.0.0": true, "2.1.1": true, "2.1.2": false} {
		if got, err := r.matches(v); err != nil || got != want {
			t.Errorf("%s: %v %v", v, got, err)
		}
	}
}

func TestOfflineLockCheck(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, "pnpm-lock.yaml")
	if err := os.WriteFile(lock, []byte("packages:\n  '@scope/util@1.0.1': {}\n  '@scope/util@1.0.2': {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "npm.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	const body = `"affected":[{"package":{"ecosystem":"npm","name":"@scope/util"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"1.0.2"}]}]},{"package":{"ecosystem":"npm","name":"@scope/util"},"versions":["1.0.1"]}]`
	for i, src := range []string{`{"id":"a",` + body + `}`, `{"id":"b","withdrawn":"2026-01-01T00:00:00Z",` + body + `}`} {
		entry, err := w.Create([]string{"a.json", "b.json"}[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err = entry.Write([]byte(src)); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := check(lock, path)
	if err != nil || len(got) != 1 || got[0] != "@scope/util@1.0.1 a" {
		t.Fatalf("matches %v error %v", got, err)
	}
	if err = os.WriteFile(path, []byte("bad zip"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = check(lock, path); err == nil {
		t.Fatal("incomplete checks must fail")
	}
}
