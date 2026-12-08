package repocheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 请求事务的 search_path 是“shared, public”，public 表的 DAO 不带 schema；shared 里出现同名表时，
// 不加限定的读写会落到那张表上。public 表一律经 Public/PublicTX 访问。
func TestPublicTablesAreAccessedWithTheSchemaQualifier(t *testing.T) {
	sql, err := os.ReadFile("../../../manifest/sql/public.sql")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, match := range regexp.MustCompile(`CREATE TABLE (?:IF NOT EXISTS )?public\.(\w+)`).FindAllStringSubmatch(string(sql), -1) {
		parts := strings.Split(match[1], "_")
		for index, part := range parts {
			parts[index] = strings.ToUpper(part[:1]) + part[1:]
		}
		names = append(names, strings.Join(parts, ""))
	}
	if len(names) == 0 {
		t.Fatal("no public tables found in public.sql")
	}
	unqualified := regexp.MustCompile(`dao\.(` + strings.Join(names, "|") + `)\.(Ctx|DB|Transaction)\(`)
	var violations []string
	err = filepath.WalkDir("../..", func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == "dao" || entry.Name() == "logs") {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range unqualified.FindAllString(string(source), -1) {
			violations = append(violations, path+": "+match)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) > 0 {
		t.Fatalf("public tables must be accessed through pgmodel.Public/PublicTX:\n%s", strings.Join(violations, "\n"))
	}
}
