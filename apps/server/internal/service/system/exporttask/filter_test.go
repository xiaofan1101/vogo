package exporttask

import (
	"reflect"
	"testing"
)

func TestExportsPreserveCompleteFilters(t *testing.T) {
	for _, resource := range []string{"user", "member"} {
		raw := `{"id":"9007199254740993","sort":{"min":"0","max":"0"},"updatedAt":{"from":"2026-09-07T02:15:32Z","to":"2026-09-07T02:15:33Z"}}`
		got, err := normalizeExportTaskQuery(resource, map[string]any{"filters": raw})
		if err != nil || got["filters"] != raw {
			t.Fatalf("%s export dropped full filter JSON: %v", resource, err)
		}
		if _, err := normalizeExportTaskQuery(resource, map[string]any{"filters": "invalid json"}); err == nil {
			t.Fatalf("%s export accepted invalid JSON", resource)
		}
	}
}
func TestUserExportPreservesAdvancedFilters(t *testing.T) {
	input := map[string]any{"phone": "123", "email": "example.test", "roleId": int64(9007199254740993), "lockedState": "locked", "createdFrom": "2026-09-06T00:00:00+08:00", "createdTo": "2026-09-07T00:00:00+08:00"}
	got, err := normalizeExportTaskQuery("user", input)
	if err != nil || !reflect.DeepEqual(got, input) {
		t.Fatalf("export lost list filters: got=%v err=%v", got, err)
	}
	if _, err := normalizeExportTaskQuery("user", map[string]any{"roleId": -1}); err == nil {
		t.Fatal("negative role ID must be rejected")
	}
}
