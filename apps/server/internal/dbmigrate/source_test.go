package dbmigrate

import (
	"strings"
	"testing"
	"testing/fstest"

	sqlfiles "vogo/manifest/sql"
)

const testInitSQL = "-- header\nBEGIN;\nCREATE TABLE a (id int);\nDO $$\nBEGIN\n  PERFORM 1;\nEND\n$$;\nCOMMIT;\n"

func testFS(migrations map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{
		"public.sql":           {Data: []byte(testInitSQL)},
		"shared.sql":           {Data: []byte(testInitSQL)},
		"migrations/README.md": {Data: []byte("rules")},
	}
	for name, content := range migrations {
		fsys["migrations/"+name] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

// 程序内置的两个初始化文件必须能被执行器加载：顶层恰好一对 BEGIN; / COMMIT;，去掉后由执行器包进同一个事务。
func TestEmbeddedSQLFilesLoad(t *testing.T) {
	source, err := Load(sqlfiles.Files)
	if err != nil {
		t.Fatalf("Load(embedded) error = %v", err)
	}
	if len(source.Init) != 2 || source.Init[0].Name != "public.sql" || source.Init[1].Name != "shared.sql" {
		t.Fatalf("init scripts = %+v; want public.sql then shared.sql", source.Init)
	}
	for _, script := range source.Init {
		for _, line := range strings.Split(script.SQL, "\n") {
			if transactionStatement(line) != "" {
				t.Fatalf("%s still contains a top-level transaction statement %q", script.Name, line)
			}
		}
		if !strings.Contains(script.SQL, "CREATE TABLE") {
			t.Fatalf("%s lost its statements while stripping BEGIN/COMMIT", script.Name)
		}
	}
}

func TestLoadSortsMigrationsAndKeepsBlockBegin(t *testing.T) {
	source, err := Load(testFS(map[string]string{
		"00002_second.sql": "SELECT 2;",
		"00001_first.sql":  "SELECT 1;",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(source.Migrations) != 2 || source.Migrations[0].Label() != "00001_first" || source.Migrations[1].Label() != "00002_second" {
		t.Fatalf("migrations = %+v; want 00001_first, 00002_second", source.Migrations)
	}
	if source.Latest() != 2 {
		t.Fatalf("Latest() = %d; want 2", source.Latest())
	}
	init := source.Init[0].SQL
	if strings.Contains(init, "BEGIN;") || strings.Contains(init, "COMMIT;") || !strings.Contains(init, "\nBEGIN\n  PERFORM 1;") {
		t.Fatalf("init SQL = %q; want top-level BEGIN;/COMMIT; removed and the DO block kept", init)
	}
	if strings.Count(init, "\n") != strings.Count(testInitSQL, "\n") {
		t.Fatal("stripped transaction lines must stay as blank lines so error line numbers match the file")
	}
	if source.Migrations[0].Checksum != checksum("SELECT 1;") {
		t.Fatal("checksum must be the SHA-256 of the file content")
	}
}

func TestLoadWithoutMigrationsUsesInitVersion(t *testing.T) {
	source, err := Load(testFS(nil))
	if err != nil {
		t.Fatal(err)
	}
	if source.Latest() != InitVersion || len(source.Migrations) != 0 {
		t.Fatalf("Latest() = %d, migrations = %d; want %d and none", source.Latest(), len(source.Migrations), InitVersion)
	}
}

func TestLoadRejectsInvalidFiles(t *testing.T) {
	cases := map[string]fstest.MapFS{
		"bad name":            testFS(map[string]string{"1_first.sql": "SELECT 1;"}),
		"upper case name":     testFS(map[string]string{"00001_First.sql": "SELECT 1;"}),
		"version zero":        testFS(map[string]string{"00000_init.sql": "SELECT 1;"}),
		"duplicate version":   testFS(map[string]string{"00001_a.sql": "SELECT 1;", "00001_b.sql": "SELECT 2;"}),
		"empty file":          testFS(map[string]string{"00001_empty.sql": " \n"}),
		"top-level begin":     testFS(map[string]string{"00001_tx.sql": "begin;\nSELECT 1;\n"}),
		"top-level commit":    testFS(map[string]string{"00001_tx.sql": "SELECT 1;\n  COMMIT;\n"}),
		"init without commit": {"public.sql": {Data: []byte("BEGIN;\nSELECT 1;\n")}, "shared.sql": {Data: []byte(testInitSQL)}, "migrations/x.md": {}},
		"init with two begins": {
			"public.sql": {Data: []byte("BEGIN;\nBEGIN;\nCOMMIT;\n")}, "shared.sql": {Data: []byte(testInitSQL)}, "migrations/x.md": {},
		},
		"missing shared.sql": {"public.sql": {Data: []byte(testInitSQL)}, "migrations/x.md": {}},
	}
	for name, fsys := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(fsys); err == nil {
				t.Fatal("Load() error = nil; want the invalid file rejected")
			}
		})
	}
}

func TestLineAtCountsCharacters(t *testing.T) {
	script := "第一行\n第二行\nSELECT x;"
	if got := lineAt(script, 1); got != 1 {
		t.Fatalf("lineAt(1) = %d; want 1", got)
	}
	// 第 9 个字符是第三行的 S（中文按一个字符计）。
	if got := lineAt(script, 9); got != 3 {
		t.Fatalf("lineAt(9) = %d; want 3", got)
	}
}
