package genfield

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/util/gvalid"

	"vogo/internal/library/fieldpolicy"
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
	if enc.Encode(value) != nil || buf.Len() > maxJSONBytes+1 {
		return false
	}
	// 保留 JSON 数字的原始十进制文本，避免嵌套数值经浏览器解析或序列化后变值。
	dec := json.NewDecoder(&buf)
	dec.UseNumber()
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return true
		}
		if err != nil {
			return false
		}
		if n, ok := tok.(json.Number); ok && !editableNumber(n) {
			return false
		}
	}
}

func editableNumber(n json.Number) bool {
	f, err := n.Float64()
	if err != nil || f < -9007199254740991 || f > 9007199254740991 {
		return false
	}
	// 去掉无效的前导和尾随零，再比较有效数字和十进制指数。无须展开巨大指数。
	parts := func(s string) (string, int) {
		coeff, e, _ := strings.Cut(strings.ToLower(s), "e")
		exp, _ := strconv.Atoi(e)
		integer, fraction, _ := strings.Cut(strings.TrimPrefix(coeff, "-"), ".")
		digits := strings.TrimLeft(integer+fraction, "0")
		if digits == "" {
			return "", 0
		}
		sig := strings.TrimRight(digits, "0")
		return sig, exp - len(fraction) + len(digits) - len(sig)
	}
	a, b := parts(n.String())
	c, d := parts(strconv.FormatFloat(f, 'g', -1, 64))
	return a == c && b == d
}

// EditableJSON 在详情返回之前拦截库中已有、浏览器无法原样回传的值，隐藏字段不参与判断。
func EditableJSON(ctx context.Context, resource, field string, value *gjson.Json) bool {
	return !fieldpolicy.CanView(ctx, resource, field) || ValidJSONSize(value)
}
