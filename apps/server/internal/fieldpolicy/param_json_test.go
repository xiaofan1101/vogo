package fieldpolicy

import (
	"errors"
	"reflect"
	"testing"
)

// 声明了下级路径的参数以 JSON 字符串提交时，GoFrame 会把字符串反序列化进结构体字段；展开后别名键才能被看到。
func TestExpandParamsDecodesJSONStringsAtDeclaredNestedPaths(t *testing.T) {
	route := Route{Inputs: map[string]string{"settings.channels": "r.channels", "rows[].name": "r.name", "remark": "r.remark"}}
	expanded, err := ExpandParams(route, map[string]any{
		"settings": ` {"Channels":["sms"]}`,
		"rows":     `[{"Name":"x"}, "{\"name\":\"y\"}"]`,
		"remark":   `{"kept":"as text"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"Channels": []any{"sms"}}; !reflect.DeepEqual(expanded["settings"], want) {
		t.Fatalf("settings: got %#v, want %#v", expanded["settings"], want)
	}
	if want := []any{map[string]any{"Name": "x"}, map[string]any{"name": "y"}}; !reflect.DeepEqual(expanded["rows"], want) {
		t.Fatalf("rows: got %#v, want %#v", expanded["rows"], want)
	}
	if expanded["remark"] != `{"kept":"as text"}` {
		t.Fatalf("a leaf string is bound as text and must stay unchanged, got %#v", expanded["remark"])
	}
	if key, aliased := NonCanonicalParamKey(route, expanded); !aliased {
		t.Fatalf("aliases inside expanded JSON must be detected, got %q", key)
	}
	for name, value := range map[string]any{"not JSON": "{oops", "scalar JSON": "5", "already an object": map[string]any{"channels": []any{}}} {
		got, err := ExpandParams(route, map[string]any{"settings": value})
		if err != nil || !reflect.DeepEqual(got["settings"], value) {
			t.Fatalf("%s: value must be kept as submitted, got %#v err=%v", name, got["settings"], err)
		}
	}
}

// 反序列化进结构体时重复的键会把 map 内容合并，按 map 解码只剩最后一次，守卫看到的与绑定结果不同，必须拒绝。
func TestExpandParamsRejectsRepeatedKeysInsideJSONStrings(t *testing.T) {
	route := Route{Inputs: map[string]string{"settings.variables": "r.variables"}}
	for _, text := range []string{
		`{"variables":{"a":"1"},"variables":{"b":"2"}}`,
		`{"variables":{"a":"1","a":"2"}}`,
	} {
		_, err := ExpandParams(route, map[string]any{"settings": text})
		var duplicate DuplicateParamKeyError
		if !errors.As(err, &duplicate) {
			t.Fatalf("%s: repeated keys must be rejected, got %v", text, err)
		}
	}
}

// 隐藏字段与原值相同也不能放行：成功与否会告诉操作人猜得对不对。只读字段仍然只能保持原值。
func TestValidateChangedDeniesHiddenFieldsWhateverTheValue(t *testing.T) {
	hidden := New([]string{"config-center:item.value:hidden"})
	if ValidateChanged(hidden, "config-center:item.value", "3000", "3000") == nil {
		t.Fatal("an unchanged hidden field must be denied")
	}
	readonly := New([]string{"config-center:item.value:readonly"})
	if err := ValidateChanged(readonly, "config-center:item.value", "3000", "3000"); err != nil {
		t.Fatalf("an unchanged read-only field must pass: %v", err)
	}
	if ValidateChanged(readonly, "config-center:item.value", "4000", "3000") == nil {
		t.Fatal("a changed read-only field must be denied")
	}
	if err := ValidateChanged(New(nil), "config-center:item.value", "4000", "3000"); err != nil {
		t.Fatalf("an editable field may change: %v", err)
	}
}
