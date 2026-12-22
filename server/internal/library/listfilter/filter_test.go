package listfilter

import (
	"strings"
	"testing"
)

func TestCompileValidatesValuesBeforeQuery(t *testing.T) {
	rules := Schema{
		"id":        {Column: "u.id", Kind: ID},
		"sort":      {Column: "u.sort", Kind: Integer},
		"discount":  {Column: "discount", Kind: Decimal},
		"gender":    {Column: "u.gender", Kind: Enum, Choices: []string{"0", "1", "2"}},
		"enabled":   {Column: "u.enabled", Kind: Boolean},
		"updatedAt": {Column: "u.updated_at", Kind: Timestamp},
		"name":      {Column: "u.name", Kind: Text},
	}
	for _, raw := range []string{
		`{"id":"9007199254740993","sort":{"min":"0","max":"0"},"gender":0,"enabled":false}`,
		`{"updatedAt":{"from":"2026-09-07T10:15:32+08:00","to":"2026-09-07T10:15:33+08:00"}}`,
		`{"sort":{"min":"-5"}}`,
		`{"discount":{"min":"0.12345678901234567890","max":".5"}}`,
	} {
		if _, err := Compile(raw, rules, nil); err != nil {
			t.Errorf("valid filters: %v", err)
		}
	}
	for _, raw := range []string{
		`{"tenantId":"other"}`, `{"password":"secret"}`, `{"id":"1 OR 1=1"}`, `{"id":1.5}`,
		`{"id":"9223372036854775808"}`, `{"gender":"unknown"}`, `{"enabled":"yes"}`,
		`{"sort":{"min":"2","max":"1"}}`, `{"sort":{"min":"0.1"}}`,
		`{"discount":{"min":"0x10"}}`, `{"discount":{"min":"0b10"}}`,
		`{"discount":{"min":"1_000"}}`, `{"discount":{"min":"1/2"}}`,
		`{"updatedAt":{"from":"2026-09-07 10:15:32"}}`,
		`{"updatedAt":{"from":"2026-09-07T00:00:00Z","to":"2026-09-07T00:00:00Z"}}`,
		`{"sort":{"unexpected":"1"}}`, `{"name":{}}`, `null`, `[]`, `{} trailing`,
		`{"name":"` + strings.Repeat("a", 201) + `"}`,
	} {
		if _, err := Compile(raw, rules, nil); err == nil {
			t.Errorf("accepted invalid filters: %s", raw)
		}
	}
}

func TestCompilePreservesIDsAndRejectsHiddenFields(t *testing.T) {
	rules := Schema{"id": {Column: "id", Kind: ID}, "validity": {Kind: Enum, Choices: []string{"expired"}, Permissions: []string{"validFrom", "validUntil"}}}
	compiled, err := Compile(`{"id":"9007199254740993"}`, rules, nil)
	if err != nil || compiled[0].value != int64(9007199254740993) {
		t.Fatalf("lost long ID: %#v %v", compiled, err)
	}
	if _, err := Compile(`{"validity":"expired"}`, rules, func(field string) bool { return field != "validUntil" }); err == nil {
		t.Fatal("hidden validity field was searchable")
	}
}
