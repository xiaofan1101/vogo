package flowcenter

import (
	"testing"

	fm "vogo/internal/model/flowcenter"
)

func validConfig() fm.Config {
	return fm.Config{Fields: []fm.Field{{Key: "amount", Label: "金额（分）", Type: "integer", Required: true}}, Steps: []fm.Step{{Key: "review", Name: "审核", Kind: "approval", Mode: "all", AssigneeType: "users", UserIDs: []string{"1001"}, DueHours: 24}}}
}
func TestConfigRejectsInvalidOrUnboundedDefinitions(t *testing.T) {
	c := validConfig()
	if err := validateConfig(c); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*fm.Config){
		func(c *fm.Config) { c.Steps = nil },
		func(c *fm.Config) { c.Fields = append(c.Fields, c.Fields[0]) },
		func(c *fm.Config) { c.Steps[0].Kind = "script" },
		func(c *fm.Config) { c.Steps[0].UserIDs = nil },
		// 发起人不能审批自己的申请，「发起人」只能用在抄送节点。
		func(c *fm.Config) { c.Steps[0].AssigneeType = "initiator" },
		func(c *fm.Config) { c.Steps[0].Condition = &fm.Condition{Field: "missing", Operator: "eq", Value: "1"} },
		func(c *fm.Config) { c.Steps[0].DueHours = -1 },
	} {
		c = validConfig()
		mutate(&c)
		if validateConfig(c) == nil {
			t.Fatalf("accepted invalid config: %+v", c)
		}
	}
}
func TestFormAndConditionUseTypedValues(t *testing.T) {
	c := validConfig()
	for _, data := range []map[string]any{{}, {"amount": 1.5}, {"amount": "garbage"}, {"amount": 2, "injected": "value"}} {
		if validateForm(c, data) == nil {
			t.Fatalf("accepted invalid form: %+v", data)
		}
	}
	data := map[string]any{"amount": float64(12345)}
	if err := validateForm(c, data); err != nil {
		t.Fatal(err)
	}
	if !matches(&fm.Condition{Field: "amount", Operator: "gte", Value: "10000"}, data) {
		t.Fatal("integer condition failed")
	}
	if matches(&fm.Condition{Field: "amount", Operator: "gt", Value: "12345"}, data) {
		t.Fatal("exclusive bound failed")
	}
	if matches(&fm.Condition{Field: "missing", Operator: "neq", Value: "0"}, data) {
		t.Fatal("missing input passed condition")
	}
}
func TestIntegerEqualityDoesNotUseScientificNotation(t *testing.T) {
	if !matches(&fm.Condition{Field: "amount", Operator: "eq", Value: "1000000"}, map[string]any{"amount": float64(1000000)}) {
		t.Fatal("large integer equality failed")
	}
}
func TestVotingRequiresAllOrOneApproval(t *testing.T) {
	if stageComplete("all", 1, 2) || !stageComplete("all", 2, 2) || !stageComplete("any", 1, 2) || stageComplete("any", 0, 2) {
		t.Fatal("invalid vote result")
	}
}
