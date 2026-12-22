package flowcenter

import (
	"testing"

	"vogo/internal/library/inputerror"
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

// 文本框填过又清空和没填一样，所有比较都不成立。以前空串算「填了」，「不等于」成立，申请会走到别的审批节点。
func TestClearedTextFieldMatchesNoCondition(t *testing.T) {
	for _, operator := range []string{"eq", "neq"} {
		for _, data := range []map[string]any{{}, {"reason": nil}, {"reason": ""}} {
			if matches(&fm.Condition{Field: "reason", Operator: operator, Value: "出差"}, data) {
				t.Fatalf("an empty field matched %s: %v", operator, data)
			}
		}
	}
	if !matches(&fm.Condition{Field: "reason", Operator: "neq", Value: "出差"}, map[string]any{"reason": "病假"}) {
		t.Fatal("a filled field did not match neq")
	}
}

// 条件拿字段不可能出现的值作比较时不能发布：「等于」永远不成立，这个审批节点会一直被悄悄跳过。
func TestConditionValueMustBePossibleForTheField(t *testing.T) {
	fields := map[string]fm.Field{
		"boolean": {Key: "x", Label: "加急", Type: "boolean"},
		"select":  {Key: "x", Label: "类型", Type: "select", Options: []string{"事假", "病假"}},
		"text":    {Key: "x", Label: "原因", Type: "text"},
	}
	for _, c := range []struct {
		field, value string
		ok           bool
	}{
		{"boolean", "true", true}, {"boolean", "false", true}, {"boolean", "是", false}, {"boolean", "", false},
		{"select", "病假", true}, {"select", "年假", false},
		{"text", "出差", true}, {"text", "", false},
	} {
		config := validConfig()
		config.Fields = append(config.Fields, fields[c.field])
		config.Steps[0].Condition = &fm.Condition{Field: "x", Operator: "eq", Value: c.value}
		if err := validateConfig(config); (err == nil) != c.ok {
			t.Errorf("%s compared with %q: err=%v, want accepted=%v", c.field, c.value, err, c.ok)
		}
	}
}

// 必填的文本只填空格等于没填；选填的只填空格也按没填处理，不参与条件比较。
func TestBlankTextCountsAsNotFilled(t *testing.T) {
	config := fm.Config{Fields: []fm.Field{{Key: "reason", Label: "事由", Type: "text", Required: true}, {Key: "note", Label: "备注", Type: "textarea"}}}
	for _, blank := range []any{nil, "", "   ", "\n\t "} {
		if err := validateForm(config, map[string]any{"reason": blank}); err == nil {
			t.Fatalf("a required text field filled with %q was accepted", blank)
		}
		if err := validateForm(config, map[string]any{"reason": "出差", "note": blank}); err != nil {
			t.Fatalf("an optional text field filled with %q was refused: %v", blank, err)
		}
		if matches(&fm.Condition{Field: "note", Operator: "neq", Value: "加急"}, map[string]any{"note": blank}) {
			t.Fatalf("%q must not satisfy any condition", blank)
		}
	}
}

// 日期时间按文字比较永远对不上（时区、秒数写法都会不同），节点会一直被跳过，所以不能用来做条件。
func TestDatetimeFieldCannotBeACondition(t *testing.T) {
	config := validConfig()
	config.Fields = append(config.Fields, fm.Field{Key: "when", Label: "出发时间", Type: "datetime"})
	config.Steps[0].Condition = &fm.Condition{Field: "when", Operator: "neq", Value: "2026-12-22T08:00:00+08:00"}
	message, ok := inputerror.Message(validateConfig(config))
	if !ok || message.Key != "flow.condition_datetime_unsupported" {
		t.Fatalf("a condition on a date and time field: %+v, want flow.condition_datetime_unsupported", message)
	}
}
