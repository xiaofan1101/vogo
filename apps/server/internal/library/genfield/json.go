package genfield

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/util/gvalid"
)

// JSON 字段允许标量、对象和数组。max-length 只能限制顶层条数，不能限制嵌套内容。
const JSONRule = "json-bytes:102400"
const maxJSONBytes = 100 * 1024

func init() {
	gvalid.RegisterRule("json-bytes", func(_ context.Context, in gvalid.RuleFuncInput) error {
		if in.Rule != JSONRule || !ValidJSONSize(in.Value.Val()) {
			return errors.New(in.Message)
		}
		return nil
	})
}

// ValidJSONSize 按紧凑 JSON 的 UTF-8 字节数计量，与前端的 JSON.stringify 一致。
func ValidJSONSize(value any) bool {
	if v, ok := value.(*gjson.Json); ok {
		if v == nil {
			return true
		}
		value = v.Var().Val()
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	// Encode 会在结尾附加一个换行。
	return enc.Encode(value) == nil && buf.Len() <= maxJSONBytes+1
}
