package fieldpolicy

import (
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/gogf/gf/v2/util/gconv"
	"github.com/gogf/gf/v2/util/gutil"
)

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

// GoFrame 用 strings.EqualFold 比较参数名，按 Unicode 简单大小写折叠：ſ(U+017F) 等同 s/S，
// K(U+212A 开尔文符号) 等同 k/K。只做 ToLower 的旧规则看不出这些别名，受限字段会被绕过。
func TestNonCanonicalParamKeyRejectsUnicodeFoldAliases(t *testing.T) {
	route := Route{
		RecordKey: "ids",
		Inputs:    map[string]string{"status": "r.status", "key": "r.key", "config.secret": "r.secret"},
	}
	for name, params := range map[string]map[string]any{
		"long s in record key": {"idſ": []any{"1"}},
		"long s in input":      {"ſtatus": 2},
		"kelvin sign":          {"Key": "x"},
		"nested long s":        {"config": map[string]any{"ſecret": "x"}},
		"fold and symbols":     {"ST_AT-Uſ": 2},
	} {
		if key, ok := NonCanonicalParamKey(route, params); !ok {
			t.Fatalf("%s: alias must be detected, got %q", name, key)
		}
	}
	// ı(U+0131)、İ(U+0130) 不在 i 的简单折叠轨道里，GoFrame 不会把它们绑定到 ids，也不算别名。
	for _, key := range []string{"ıds", "İds", "i ds"} {
		if found, ok := NonCanonicalParamKey(route, map[string]any{key: []any{"1"}}); ok {
			t.Fatalf("%q is not bound by GoFrame and must not be reported, got %q", key, found)
		}
	}
}

// 规范键名必须与 GoFrame 的模糊匹配完全一致：两个键规范形相同，当且仅当 GoFrame 认为它们是同一个参数
// （ASCII 符号去掉、非 ASCII 字符全部保留，再按 Unicode 简单折叠比较）。逐个码点穷举，不靠抽样。
func TestCanonicalParamKeyMatchesGoFrameForEveryRune(t *testing.T) {
	sameForGoFrame := func(a, b string) bool {
		found, _ := gutil.MapPossibleItemByKey(map[string]any{a: true}, b)
		return found != ""
	}
	check := func(a, b string) {
		t.Helper()
		if got, want := CanonicalParamKey(a) == CanonicalParamKey(b), sameForGoFrame(a, b); got != want {
			t.Fatalf("CanonicalParamKey treats %q and %q as same=%v, GoFrame same=%v", a, b, got, want)
		}
	}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		key := "a" + string(r) + "b"
		check(key, "ab")
		check(key, "AB")
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			check(key, "A"+string(f)+"B")
		}
	}
	for _, pair := range [][2]string{
		{"status", "ſtatus"}, {"status", "STATUſ"}, {"key", "Key"}, {"name", "NAME"},
		{"ids", "ıds"}, {"ids", "İds"}, {"ids", "i_d-s s.s"}, {"ids", "i\u200bds"}, {"ids", "ｉds"},
		{"strasse", "straße"}, {"ohm", "Ωhm"}, {"aa", "Åa"},
	} {
		check(pair[0], pair[1])
	}
}

// 规范键名同样要和 gconv.Struct 实际把参数绑定到哪个字段一致。
func TestCanonicalParamKeyMatchesStructBinding(t *testing.T) {
	type target struct {
		Status int
		Ids    []int64
	}
	for _, key := range []string{"status", "Status", "ſtatus", "STATUſ", "st_at-us", "st atus", "s\u00adtatus", "ｓtatus",
		"ids", "IDS", "idſ", "ıds", "i.d.s", "i ds", "ids\u200b"} {
		var bound target
		if err := gconv.Struct(map[string]any{key: 7}, &bound); err != nil {
			t.Fatal(err)
		}
		statusBound := bound.Status == 7
		idsBound := len(bound.Ids) == 1
		if statusBound != (CanonicalParamKey(key) == CanonicalParamKey("Status")) ||
			idsBound != (CanonicalParamKey(key) == CanonicalParamKey("Ids")) {
			t.Fatalf("key %q: bound status=%v ids=%v, canonical=%q", key, statusBound, idsBound, CanonicalParamKey(key))
		}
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
