package i18n

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"vogo/internal/library/bizctx"
)

func TestStoredParamsRoundTripThroughJSON(t *testing.T) {
	restore := useCatalog(t, map[Lang]map[string]string{
		ZhCN: {"demo.flow_todo": "{flow}待你审批（第 {step} 步，单号 {id}）", "demo.flow": "请假流程"},
		EnUS: {"demo.flow_todo": "{flow} is waiting for your approval (step {step}, no. {id})", "demo.flow": "Leave request"},
	})
	defer restore()

	params := Params{"flow": M("demo.flow"), "step": 2, "id": int64(1234567890123456789)}
	raw, err := json.Marshal(EncodeParams(params))
	if err != nil {
		t.Fatal(err)
	}
	decoded := DecodeParams(string(raw))
	if got := Text(ZhCN, "demo.flow_todo", decoded); got != "请假流程待你审批（第 2 步，单号 1234567890123456789）" {
		t.Fatalf("zh = %q", got)
	}
	if got := Text(EnUS, "demo.flow_todo", decoded); got != "Leave request is waiting for your approval (step 2, no. 1234567890123456789)" {
		t.Fatalf("en = %q", got)
	}
}

func TestDecodeParamsToleratesEmptyAndInvalidJSON(t *testing.T) {
	for _, raw := range []string{"", "null", "{}", "not json", "[1,2]"} {
		if got := DecodeParams(raw); len(got) != 0 {
			t.Errorf("DecodeParams(%q) = %v, want empty", raw, got)
		}
	}
}

func TestEncodeParamsKeepsPlainValues(t *testing.T) {
	got := EncodeParams(Params{"name": "张三", "nested": M("demo.x", Params{"n": 1})})
	want := map[string]any{"name": "张三", "nested": map[string]any{"key": "demo.x", "params": map[string]any{"n": 1}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("EncodeParams = %#v", got)
	}
	if EncodeParams(nil) == nil {
		t.Fatal("EncodeParams(nil) 应返回空对象，便于写进 NOT NULL 的 jsonb 列")
	}
}

func TestStoredRendersInTheRequestLanguage(t *testing.T) {
	restore := useCatalog(t, map[Lang]map[string]string{
		ZhCN: {"demo.done": "导出完成：{file}"},
		EnUS: {"demo.done": "Export finished: {file}"},
	})
	defer restore()

	ctx := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(EnUS)})
	if got := Stored(ctx, "demo.done", `{"file":"用户.csv"}`); got != "Export finished: 用户.csv" {
		t.Fatalf("Stored = %q", got)
	}
}

func TestMatchingKeysSearchesTheTranslatedText(t *testing.T) {
	restore := useCatalog(t, map[Lang]map[string]string{
		ZhCN: {"demo.list": "查询列表", "demo.delete": "删除", "demo.todo": "流程待办：{title}"},
		EnUS: {"demo.list": "List query", "demo.delete": "Delete", "demo.todo": "Flow to-do: {title}"},
	})
	defer restore()

	keys := []string{"demo.list", "demo.delete", "demo.todo"}
	if got := MatchingKeys(ZhCN, keys, "删除"); !reflect.DeepEqual(got, []string{"demo.delete"}) {
		t.Fatalf("zh = %v", got)
	}
	if got := MatchingKeys(EnUS, keys, "LIST"); !reflect.DeepEqual(got, []string{"demo.list"}) {
		t.Fatalf("en, case-insensitive = %v", got)
	}
	// 占位符本身不参与匹配。
	if got := MatchingKeys(EnUS, keys, "title"); len(got) != 0 {
		t.Fatalf("placeholder matched = %v", got)
	}
	if got := KeysWithPrefix("demo.d"); !reflect.DeepEqual(got, []string{"demo.delete"}) {
		t.Fatalf("KeysWithPrefix = %v", got)
	}
}

func TestListParamsJoinPerLanguageAndSurviveStorage(t *testing.T) {
	restore := useCatalog(t, map[Lang]map[string]string{
		ZhCN: {"demo.joined": "{errors}", "demo.a": "甲失败", "demo.b": "乙失败：{code}"},
		EnUS: {"demo.joined": "{errors}", "demo.a": "A failed", "demo.b": "B failed: {code}"},
	})
	defer restore()

	params := Params{"errors": List{M("demo.a"), M("demo.b", Params{"code": 7}), "raw text"}}
	raw, err := json.Marshal(EncodeParams(params))
	if err != nil {
		t.Fatal(err)
	}
	decoded := DecodeParams(string(raw))
	if got := Text(ZhCN, "demo.joined", decoded); got != "甲失败；乙失败：7；raw text" {
		t.Fatalf("zh = %q", got)
	}
	if got := Text(EnUS, "demo.joined", decoded); got != "A failed; B failed: 7; raw text" {
		t.Fatalf("en = %q", got)
	}
}

func TestSearchConditionMatchesTranslatedTextRawTextAndParams(t *testing.T) {
	restore := useCatalog(t, map[Lang]map[string]string{
		ZhCN: {"demo.cancelled": "已由管理员取消", "other.cancelled": "已取消"},
		EnUS: {"demo.cancelled": "Cancelled by an administrator", "other.cancelled": "Cancelled"},
	})
	defer restore()

	ctx := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(EnUS)})
	sql, args := SearchCondition(ctx, "e.error", "e.text_params", KeysWithPrefix("demo."), "admin%")
	want := "(e.error ILIKE ? OR EXISTS (SELECT 1 FROM jsonb_path_query(e.text_params, 'strict $.**') v WHERE (jsonb_typeof(v) IN ('string','number') AND v #>> '{}' ILIKE ?)))"
	if sql != want || len(args) != 2 || args[0] != `%admin\%%` {
		t.Fatalf("escaped keyword: sql=%s args=%v", sql, args)
	}
	sql, args = SearchCondition(ctx, "e.error", "", KeysWithPrefix("demo."), "administrator")
	if sql != "(e.error ILIKE ? OR e.error IN (?))" || !reflect.DeepEqual(args[1], []string{"demo.cancelled"}) {
		t.Fatalf("translated: sql=%s args=%v", sql, args)
	}
	if sql, _ := SearchCondition(ctx, "e.error", "", nil, "  "); sql != "" {
		t.Fatalf("blank keyword = %q", sql)
	}
}

func TestSeedKeysAreLocalizedInJSONAndParams(t *testing.T) {
	restore := useCatalog(t, map[Lang]map[string]string{
		ZhCN: {"role.seed.admin": "管理员", "role.disabled": "角色「{name}」已停用"},
		EnUS: {"role.seed.admin": "Administrator", "role.disabled": "The role {name} is disabled"},
	})
	defer restore()

	raw := []byte(`{"items":[{"name":"role.seed.admin","remark":"role.seed.unknown"},{"name":"自定义角色"}],"note":"see role.seed.admin"}`)
	got := string(LocalizeSeedJSON(EnUS, raw))
	want := `{"items":[{"name":"Administrator","remark":"role.seed.unknown"},{"name":"自定义角色"}],"note":"see role.seed.admin"}`
	if got != want {
		t.Fatalf("LocalizeSeedJSON = %s", got)
	}
	if same := []byte(`{"name":"x"}`); string(LocalizeSeedJSON(EnUS, same)) != string(same) {
		t.Fatal("JSON without seed keys must stay unchanged")
	}
	if got := Text(EnUS, "role.disabled", Params{"name": "role.seed.admin"}); got != "The role Administrator is disabled" {
		t.Fatalf("seed param = %q", got)
	}
	if got := SeedText(ZhCN, "role.seed.admin"); got != "管理员" {
		t.Fatalf("SeedText = %q", got)
	}
	if !reflect.DeepEqual(SeedKeys("role"), []string{"role.seed.admin"}) {
		t.Fatalf("SeedKeys = %v", SeedKeys("role"))
	}
}

// 编辑表单显示译文：原样提交回来（任一语言的译文或编码本身）时保留编码，改过的按提交的文字存。
func TestKeepSeedKeyOnlyWhenTheTextIsUnchanged(t *testing.T) {
	restore := useCatalog(t, map[Lang]map[string]string{
		ZhCN: {"role.seed.admin": "管理员"},
		EnUS: {"role.seed.admin": "Administrator"},
	})
	defer restore()

	cases := []struct{ stored, submitted, want string }{
		{"role.seed.admin", "管理员", "role.seed.admin"},
		{"role.seed.admin", "Administrator", "role.seed.admin"},
		{"role.seed.admin", "role.seed.admin", "role.seed.admin"},
		{"role.seed.admin", "系统管理员", "系统管理员"},
		{"role.seed.admin", "", ""},
		{"自定义角色", "管理员", "管理员"},
		{"role.seed.unknown", "管理员", "管理员"},
	}
	for _, c := range cases {
		if got := KeepSeedKey(c.stored, c.submitted); got != c.want {
			t.Errorf("KeepSeedKey(%q, %q) = %q, want %q", c.stored, c.submitted, got, c.want)
		}
	}
}
