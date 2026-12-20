package inputerror

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gvalid"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
)

func english() context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
}

// 按编码创建的报错：服务器日志里是中文，返回给调用方时按请求语言渲染，并带上编码。
func TestKeyedErrorsRenderInTheRequestLanguage(t *testing.T) {
	err := New(consts.CodeParamInvalid, "common.internal_error")
	if got := err.Error(); got != "系统内部错误，请稍后重试" {
		t.Fatalf("Error() = %q, want the Chinese text for server logs", got)
	}
	reason, message, ok := ClientText(english(), err)
	if !ok || reason != "common.internal_error" || message != "Internal server error. Please try again later." {
		t.Fatalf("ClientText = %q %q %v", reason, message, ok)
	}
	reason, message, _ = ClientText(context.Background(), Invalid("common.internal_error"))
	if reason != "common.internal_error" || message != "系统内部错误，请稍后重试" {
		t.Fatalf("default language ClientText = %q %q", reason, message)
	}
	if gerror.Code(err).Code() != consts.CodeParamInvalid {
		t.Fatalf("code = %d", gerror.Code(err).Code())
	}
}

func TestWrappedClientErrorKeepsCodeAndLocalizedMessage(t *testing.T) {
	err := Invalid("validation.body_too_large", i18n.Params{"max": 8})
	err = gerror.Wrapf(gerror.Wrap(err, "read upload"), "import batch %d", 42)
	if got := gerror.Code(err).Code(); got != consts.CodeParamInvalid {
		t.Fatalf("wrapped code = %d, want %d", got, consts.CodeParamInvalid)
	}
	reason, message, ok := ClientText(english(), err)
	if !ok || reason != "validation.body_too_large" || message != "The request body exceeds the 8 MB limit." {
		t.Fatalf("wrapped ClientText = %q %q %v", reason, message, ok)
	}
	if _, _, ok := ClientText(english(), gerror.Wrap(gerror.New("internal detail"), "read upload")); ok {
		t.Fatal("wrapping an internal error must not make it visible to the caller")
	}
}

// 校验标签里写的是编码：GoFrame 把它原样作为提示，返回时按请求语言翻译。
func TestValidationMessagesWrittenAsKeysAreTranslated(t *testing.T) {
	err := gvalid.New().Data("").Rules("required").Messages("common.internal_error").Run(context.Background())
	if err == nil {
		t.Fatal("validation passed")
	}
	reason, message, ok := ClientText(english(), gerror.NewCode(gcode.CodeValidationFailed, err.FirstError().Error()))
	if !ok || reason != "common.internal_error" || message != "Internal server error. Please try again later." {
		t.Fatalf("ClientText = %q %q %v", reason, message, ok)
	}
}

// 还没改成编码的报错原样返回，没有编码；内部错误不返回给调用方。
func TestUnkeyedAndInternalErrors(t *testing.T) {
	reason, message, ok := ClientText(english(), gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "旧的中文提示"))
	if !ok || reason != "" || message != "旧的中文提示" {
		t.Fatalf("legacy ClientText = %q %q %v", reason, message, ok)
	}
	if _, _, ok := ClientText(english(), gerror.New("数据库连接失败")); ok {
		t.Fatal("an internal error must not be returned to the caller")
	}
	_, message, _ = ClientText(english(), gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), strings.Repeat("长", 300)))
	if message != i18n.Text(i18n.EnUS, RequestFailedKey, nil) {
		t.Fatalf("an unsafe message must be replaced, got %q", message)
	}
}
