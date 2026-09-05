package cmd

import (
	"os"
	"strings"
	"testing"
)

func TestEditableBinaryStatusRoutesAreMounted(t *testing.T) {
	source, err := os.ReadFile("cmd.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for _, binding := range []string{
		"admin.AgentManager.ConfigurationStatus",
		"admin.AppConfig.SetStatus",
		"admin.Cms.BlockStatus",
		"admin.Cms.CategoryStatus",
		"admin.Cms.DocumentCategoryStatus",
		"admin.Cms.PageStatus",
		"admin.ConfigCenter.AppStatus",
		"admin.ConfigCenter.ItemStatus",
		"admin.Dept.SetStatus",
		"admin.JobCenter.TaskAgentConfigurationStatus",
		"admin.Member.GroupStatus",
		"admin.Member.LevelStatus",
		"admin.Member.MenuStatus",
		"admin.Menu.SetStatus",
	} {
		if !strings.Contains(text, "group.Bind("+binding+")") {
			t.Fatalf("status route is not mounted: %s", binding)
		}
	}
}
