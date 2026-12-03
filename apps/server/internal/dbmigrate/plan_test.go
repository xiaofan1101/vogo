package dbmigrate

import (
	"strings"
	"testing"
)

func testSource(t *testing.T, migrations map[string]string) Source {
	t.Helper()
	source, err := Load(testFS(migrations))
	if err != nil {
		t.Fatal(err)
	}
	return source
}

func appliedOf(source Source, versions ...int64) []Applied {
	records := []Applied{{Version: InitVersion, Name: "init"}}
	for _, version := range versions {
		for _, script := range source.Migrations {
			if script.Version == version {
				records = append(records, Applied{Version: version, Name: script.Name, Checksum: script.Checksum})
			}
		}
	}
	return records
}

func TestPlanUpgradeReturnsPendingInOrder(t *testing.T) {
	source := testSource(t, map[string]string{"00001_a.sql": "SELECT 1;", "00002_b.sql": "SELECT 2;", "00003_c.sql": "SELECT 3;"})

	pending, err := planUpgrade(source, appliedOf(source, 1))

	if err != nil || len(pending) != 2 || pending[0].Version != 2 || pending[1].Version != 3 {
		t.Fatalf("planUpgrade() = %+v, %v; want 00002 then 00003", pending, err)
	}
}

func TestPlanUpgradeUpToDate(t *testing.T) {
	source := testSource(t, map[string]string{"00001_a.sql": "SELECT 1;"})

	pending, err := planUpgrade(source, appliedOf(source, 1))

	if err != nil || len(pending) != 0 {
		t.Fatalf("planUpgrade() = %+v, %v; want nothing pending", pending, err)
	}
}

func TestPlanUpgradeRefusesMismatches(t *testing.T) {
	source := testSource(t, map[string]string{"00001_a.sql": "SELECT 1;", "00002_b.sql": "SELECT 2;", "00003_c.sql": "SELECT 3;"})
	cases := []struct {
		name    string
		applied []Applied
		want    string
	}{
		{name: "database newer", applied: append(appliedOf(source, 1), Applied{Version: 9, Name: "future"}), want: "数据库比程序新"},
		{name: "edited file", applied: []Applied{{Version: 0}, {Version: 1, Name: "a", Checksum: checksum("SELECT 'old';")}}, want: "内容被改过"},
		{name: "gap", applied: appliedOf(source, 1, 3), want: "编号低于已执行的最高版本"},
		{name: "missing init", applied: appliedOf(source, 1)[1:], want: "缺少初始化版本"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := planUpgrade(source, testCase.applied)
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("planUpgrade() error = %v; want it to mention %q", err, testCase.want)
			}
		})
	}
}

func TestCheckVersions(t *testing.T) {
	source := testSource(t, map[string]string{"00001_a.sql": "SELECT 1;", "00002_b.sql": "SELECT 2;"})
	cases := []struct {
		name    string
		applied []int64
		want    string
	}{
		{name: "matches", applied: []int64{0, 1, 2}},
		{name: "database older", applied: []int64{0, 1}, want: "数据库版本 1 低于程序需要的 2"},
		{name: "database newer", applied: []int64{0, 1, 2, 3}, want: "数据库版本 3 高于程序版本 2"},
		{name: "no init record", applied: []int64{1, 2}, want: "未执行 00000"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := checkVersions(source, testCase.applied)
			if testCase.want == "" {
				if err != nil {
					t.Fatalf("checkVersions() error = %v; want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("checkVersions() error = %v; want it to mention %q", err, testCase.want)
			}
		})
	}
}
