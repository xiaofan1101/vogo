package fieldpolicy

import "testing"

// GoFrame 绑定参数时忽略大小写和符号；与规范键名写法不同的参数会绕过字段守卫，必须拒绝。
func TestNonCanonicalParamKeyRejectsAliasesOfDeclaredKeys(t *testing.T) {
	route := Route{
		RecordKey: "id",
		Inputs:    map[string]string{"remark": "r.remark", "config.secret": "r.secret", "items[].name": "r.name"},
		Queries:   map[string]string{"status": "r.status"},
	}
	for name, params := range map[string]map[string]any{
		"record key":    {"Id": "5"},
		"input":         {"re_mark": "x"},
		"query":         {"STATUS": 1},
		"nested input":  {"config": map[string]any{"Secret": "x"}},
		"array element": {"items": []any{map[string]any{"Name": "x"}}},
	} {
		if key, ok := NonCanonicalParamKey(route, params); !ok {
			t.Fatalf("%s: alias must be detected, got %q", name, key)
		}
	}
	canonical := map[string]any{"id": "5", "remark": "x", "status": 1, "config": map[string]any{"secret": "x"}, "items": []any{map[string]any{"name": "x"}}, "pageSize": 10}
	if key, ok := NonCanonicalParamKey(route, canonical); ok {
		t.Fatalf("canonical keys must pass, got %q", key)
	}
}

// 附件「上传人」筛选会匹配用户姓名和用户名；隐藏了用户姓名时不能再用它筛选，否则可逐字推断隐藏的姓名。
func TestAttachmentUploaderFilterFollowsUserNameVisibility(t *testing.T) {
	p := New([]string{"system:user.realName:hidden"})

	if p.CanView("system:attachment", "uploader") {
		t.Fatal("the uploader filter must be hidden when user real names are hidden")
	}
	if !New(nil).CanView("system:attachment", "uploader") {
		t.Fatal("the uploader filter stays available by default")
	}
}
