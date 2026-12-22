package batchids

import (
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
)

func TestNormalizeInt64(t *testing.T) {
	got, err := NormalizeInt64([]int64{3, 1, 3, 2})
	if err != nil {
		t.Fatalf("NormalizeInt64 returned error: %v", err)
	}
	want := []int64{1, 2, 3}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("NormalizeInt64() = %v, want %v", got, want)
		}
	}
	tooMany := make([]int64, MaxSize+1)
	for i := range tooMany {
		tooMany[i] = int64(i + 1)
	}
	for name, check := range map[string]struct {
		ids []int64
		key string
	}{
		"empty":        {nil, "common.batch_ids_required"},
		"non-positive": {[]int64{5, 0}, "common.batch_id_invalid"},
		"negative":     {[]int64{-1}, "common.batch_id_invalid"},
		"oversized":    {tooMany, "common.batch_limit"},
	} {
		_, err := NormalizeInt64(check.ids)
		assertInputError(t, name, err, check.key)
	}
}

func TestNormalizeStrings(t *testing.T) {
	got, err := NormalizeStrings([]string{" b ", "a", "b"})
	if err != nil {
		t.Fatalf("NormalizeStrings returned error: %v", err)
	}
	want := []string{"a", "b"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("NormalizeStrings() = %v, want %v", got, want)
		}
	}
	tooMany := make([]string, MaxSize+1)
	for i := range tooMany {
		tooMany[i] = string(rune('a' + i%26))
	}
	for name, check := range map[string]struct {
		ids []string
		key string
	}{
		"empty":     {nil, "common.batch_ids_required"},
		"blank":     {[]string{"a", " "}, "common.batch_id_invalid"},
		"oversized": {tooMany, "common.batch_limit"},
	} {
		_, err := NormalizeStrings(check.ids)
		assertInputError(t, name, err, check.key)
	}
}

// 批量 ID 不合法是调用方的输入错误：带参数错误码和翻译表里的编码，接口按请求语言返回提示，不能变成「系统内部错误」。
func assertInputError(t *testing.T, name string, err error, key string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: the batch must be rejected", name)
		return
	}
	if code := gerror.Code(err).Code(); code != consts.CodeParamInvalid {
		t.Errorf("%s: error code = %d, want the input error code %d (%v)", name, code, consts.CodeParamInvalid, err)
	}
	if message, ok := inputerror.Message(err); !ok || message.Key != key {
		t.Errorf("%s: error key = %q (keyed %v), want %s (%v)", name, message.Key, ok, key, err)
	}
}
