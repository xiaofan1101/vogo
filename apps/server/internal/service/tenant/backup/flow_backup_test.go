package backup

import (
	"encoding/json"
	"testing"

	"vogo/internal/snapshot"
)

func TestFlowRestorePreservesLargeIDsAndStopsActiveCopies(t *testing.T) {
	tables := map[string]json.RawMessage{
		"flow_definition": json.RawMessage(`[{"id":90071992547409931,"enabled":true}]`),
		"flow_version":    json.RawMessage(`[{"id":90071992547409932,"definition_id":90071992547409931}]`),
		"flow_instance":   json.RawMessage(`[{"id":90071992547409933,"tenant_id":"copy","status":"running"}]`),
		"flow_task":       json.RawMessage(`[{"id":90071992547409934,"instance_id":90071992547409933,"status":"pending"}]`),
	}
	if e := prepareFlowRestore(tables); e != nil {
		t.Fatal(e)
	}
	var rows []map[string]any
	if e := json.Unmarshal(tables["flow_instance"], &rows); e != nil {
		t.Fatal(e)
	}
	if rows[0]["status"] != "cancelled" || rows[0]["ended_at"] == nil {
		t.Fatal("restored active flow was not stopped")
	}
	if !json.Valid(tables["flow_event"]) {
		t.Fatal("missing restore audit")
	}
	// Inspect the JSON digits directly: float decoding would have rounded this ID.
	if string(tables["flow_definition"]) != `[{"enabled":false,"id":90071992547409931}]` {
		t.Fatalf("large ID changed: %s", tables["flow_definition"])
	}
}
func TestFlowRestoreRejectsOwnershipOrphans(t *testing.T) {
	if e := prepareFlowRestore(map[string]json.RawMessage{"flow_task": json.RawMessage(`[{"id":1,"instance_id":2}]`)}); e == nil {
		t.Fatal("restored orphan task")
	}
}

func TestFlowRestoreRemovedIdentitiesCannotCollideOrReauthorize(t *testing.T) {
	tables := map[string]json.RawMessage{
		"admin_user":           json.RawMessage(`[{"id":10},{"id":11}]`),
		"admin_role":           json.RawMessage(`[{"id":20}]`),
		"flow_definition":      json.RawMessage(`[{"id":1}]`),
		"flow_definition_role": json.RawMessage(`[{"id":2,"definition_id":1,"role_id":0},{"id":3,"definition_id":1,"role_id":0},{"id":4,"definition_id":1,"role_id":20}]`),
		"flow_instance":        json.RawMessage(`[{"id":5,"status":"approved"}]`),
		"flow_task":            json.RawMessage(`[{"id":6,"instance_id":5,"assignee_id":0,"assignee_name":"原审批人甲","status":"approved"},{"id":7,"instance_id":5,"assignee_id":0,"assignee_name":"原审批人乙","status":"approved"}]`),
		"flow_delegation":      json.RawMessage(`[{"id":8,"user_id":0,"delegate_id":0,"enabled":true},{"id":9,"user_id":10,"delegate_id":11,"enabled":true}]`),
	}
	if err := prepareFlowRestore(tables); err != nil {
		t.Fatal(err)
	}
	grants, _ := snapshot.DecodeRestoreRows(tables["flow_definition_role"])
	delegations, _ := snapshot.DecodeRestoreRows(tables["flow_delegation"])
	tasks, _ := snapshot.DecodeRestoreRows(tables["flow_task"])
	if len(grants) != 1 || snapshot.StringFromJSON(grants[0]["role_id"]) != "20" {
		t.Fatal("restored invalid grant")
	}
	if len(delegations) != 1 || delegations[0]["enabled"] != false {
		t.Fatal("restored invalid or enabled delegation")
	}
	if len(tasks) != 2 || snapshot.StringFromJSON(tasks[0]["assignee_id"]) != "-6" || snapshot.StringFromJSON(tasks[1]["assignee_id"]) != "-7" || tasks[0]["assignee_name"] != "原审批人甲" {
		t.Fatal("historical assignees collided or names lost")
	}
}
