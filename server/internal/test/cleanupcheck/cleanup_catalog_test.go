package cleanupcheck

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"vogo/internal/library/cleanupcatalog"
)

// 每项登记的清理都要在孤儿检查测试里有一组跨保留期的父子数据，测试里的每组数据也要对应一项登记的清理；
// 新增清理只登记不造数据，这里失败。
func TestEveryCleanupHasOrphanScenario(t *testing.T) {
	registered := map[string]bool{}
	for _, cleanup := range cleanupcatalog.All() {
		registered[cleanup.Name] = true
		if _, ok := cleanupScenarios[cleanup.Name]; !ok {
			t.Errorf("cleanup %s is registered but has no data in cleanupScenarios: seed parents and children on both sides of its retention", cleanup.Name)
		}
	}
	for name := range cleanupScenarios {
		if !registered[name] {
			t.Errorf("cleanupScenarios[%q] matches no registered cleanup", name)
		}
	}
}

// 登记清理的包要被孤儿检查测试引入，否则它的 init 不运行，登记的清理不会被检查。
func TestEveryRegisteringPackageIsImported(t *testing.T) {
	internalDir := filepath.Join("..", "..")
	registering := map[string]bool{}
	err := filepath.WalkDir(internalDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.Contains(string(source), "cleanupcatalog.Register(") {
			return nil
		}
		relative, err := filepath.Rel(internalDir, filepath.Dir(path))
		if err != nil {
			return err
		}
		registering["vogo/internal/"+filepath.ToSlash(relative)] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "cleanup_orphan_pg_test.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	imported := map[string]bool{}
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		imported[path] = true
	}
	var missing []string
	for pkg := range registering {
		if !imported[pkg] {
			missing = append(missing, pkg)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("packages registering cleanups are not imported by cleanup_orphan_pg_test.go: %s", strings.Join(missing, ", "))
	}
	if len(registering) == 0 {
		t.Error("no cleanupcatalog.Register call was found; the scan is broken")
	}
}
