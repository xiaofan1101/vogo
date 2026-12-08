package repocheck

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// 平台内置任务都是周期性维护：调度晚了或服务重启错过触发时要补执行一次，不能整次跳过；
// misfire_policy=0 只容忍 2 秒延迟，每日任务一旦错过就要等到第二天。
func TestPlatformSeedTasksCatchUpMissedRuns(t *testing.T) {
	content, err := os.ReadFile("../../../manifest/sql/shared.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	start := strings.Index(sql, "INSERT INTO shared.sys_cron ")
	if start < 0 {
		t.Fatal("platform cron seed not found")
	}
	block := sql[start : start+strings.Index(sql[start:], ";\n")]
	rows := regexp.MustCompile(`\n  \((\d+), 'default', '([^']+)', '[^']*', '[^']*', '[^']*', (\d),`).FindAllStringSubmatch(block, -1)
	if len(rows) == 0 {
		t.Fatal("no platform cron rows parsed")
	}
	for _, row := range rows {
		if row[3] != "1" {
			t.Errorf("platform task %s %s must catch up missed runs, misfire_policy=%s", row[1], row[2], row[3])
		}
	}
}
