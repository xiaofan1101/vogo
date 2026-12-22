package backup

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// 恢复时进行中的流程实例取消、补一条「恢复时取消」的流程事件；大于 2^53 的编号原样写回，不经过浮点数。
func TestFlowRestoreStopsActiveInstancesAndKeepsLargeIDs(t *testing.T) {
	flow := newRestoreFlowRewrite(time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC))
	instances, events, err := flow.rewriteBatch(backupRowBatch{
		[]byte(`{"id":90071992547409933,"tenant_id":"copy","status":"running"}`),
		[]byte(`{"id":90071992547409935,"tenant_id":"copy","status":"approved"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(instances), &rows); err != nil {
		t.Fatal(err)
	}
	if rows[0]["status"] != "cancelled" || rows[0]["ended_at"] != "2026-12-16T08:00:00Z" || rows[1]["status"] != "approved" {
		t.Fatalf("only active instances are cancelled: %s", instances)
	}
	if !strings.Contains(instances, "90071992547409933") || !strings.Contains(instances, "90071992547409935") {
		t.Fatalf("large IDs changed: %s", instances)
	}
	if len(events) != 1 || events[0]["action"] != "restore_cancelled" {
		t.Fatalf("missing restore audit: %v", events)
	}
}
