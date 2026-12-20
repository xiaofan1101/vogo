package flowcenter

import (
	"encoding/json"
	"strings"
	"testing"

	flowcenterapi "vogo/api/admin/flowcenter"
	definitionsv1 "vogo/api/admin/flowcenter/definitions/v1"
	instancesv1 "vogo/api/admin/flowcenter/instances/v1"
	fm "vogo/internal/model/flowcenter"
)

func TestFlowTransportKeepsNestedConfigAndBigIDs(t *testing.T) {
	in := definitionsv1.UpdateReq{ID: 90071992547409931, Fields: definitionsv1.Fields{Config: flowcenterapi.Config{Fields: []flowcenterapi.Field{{Key: "reason", Label: "理由", Type: "text", Required: true}}, Steps: []flowcenterapi.Step{{UserIDs: []string{"90071992547409932"}}}}}}
	m, e := Convert[fm.DefinitionUpdateInput](in)
	if e != nil {
		t.Fatal(e)
	}
	if m.ID != in.ID || len(m.Config.Fields) != 1 || len(m.Config.Steps[0].UserIDs) != 1 {
		t.Fatal("nested input mapping failed")
	}
	res, e := Reply[instancesv1.GetOneRes](fm.Detail{Instance: fm.Instance{ID: in.ID}, Config: m.Config, FormData: map[string]any{"reason": "测试"}}, nil)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := json.Marshal(res)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(raw), `"id":"90071992547409931"`) || !strings.Contains(string(raw), `"reason":"测试"`) {
		t.Fatalf("bad response: %s", raw)
	}
}
