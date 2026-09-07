package flowcenter

import (
	"encoding/json"
	"strings"
	"testing"

	api "vogo/api/admin/flowcenter"
	fm "vogo/internal/model/flowcenter"
)

func TestFlowTransportKeepsNestedConfigAndBigIDs(t *testing.T) {
	in := api.FlowSaveDefinitionReq{DefinitionInput: api.DefinitionInput{ID: 90071992547409931, Config: api.Config{Fields: []api.Field{{Key: "reason", Label: "理由", Type: "text", Required: true}}, Steps: []api.Step{{UserIDs: []string{"90071992547409932"}}}}}}
	m, e := convert[fm.DefinitionInput](in)
	if e != nil {
		t.Fatal(e)
	}
	if m.ID != in.ID || len(m.Config.Fields) != 1 || len(m.Config.Steps[0].UserIDs) != 1 {
		t.Fatal("nested input mapping failed")
	}
	res, e := reply[api.FlowDetailRes](fm.Detail{Instance: fm.Instance{ID: in.ID}, Config: m.Config, FormData: map[string]any{"reason": "测试"}}, nil)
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
