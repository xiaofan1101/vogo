package agentmanager

import (
	"os"
	"strings"
	"testing"
)

func TestJoinedAdminListCountProjectsOnlyPrimaryKey(t *testing.T) {
	files := map[string]string{
		"admin_certificate.go": `model = model.Fields("a.*,e.code AS environment_code,e.name AS environment_name")`,
		"admin_diagnostic.go":  `model = model.Fields("d.*,e.name AS environment_name,n.agent_id,n.name AS agent_name")`,
		"admin_environment.go": `model = model.Fields("c.*,e.code AS environment_code,e.name AS environment_name")`,
		"admin_node.go":        `model = model.Fields("n.*,e.code AS environment_code,e.name AS environment_name")`,
	}
	for file, expected := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		source := string(raw)
		countAt := strings.Index(source, "model.Clone().Count()")
		projectionAt := strings.Index(source, expected)
		if countAt < 0 || projectionAt < 0 || countAt > projectionAt {
			t.Fatalf("%s must apply the row projection only after Count", file)
		}
	}
}
