package inputerror

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/i18n"
)

// New 创建给调用方看的报错。code 是数字码，决定 HTTP 状态和报错大类；key 是翻译表里的编码，params 是文案参数。
// err.Error() 是默认语言（中文）的文案，供服务器日志和测试；返回给调用方时按请求语言重新渲染，并带上编码。
func New(code int, key string, params ...i18n.Params) error {
	return newSkip(code, key, params)
}

// Invalid 创建参数或业务校验不通过的报错（CodeParamInvalid），用法同 New。
func Invalid(key string, params ...i18n.Params) error {
	return newSkip(consts.CodeParamInvalid, key, params)
}

func newSkip(code int, key string, params []i18n.Params) error {
	merged := i18n.Merge(params...)
	// skip 2：跳过 newSkip 和 New/Invalid，堆栈从调用方开始。
	return gerror.NewCodeSkip(gcode.New(code, key, merged), 2, i18n.Text(i18n.Default, key, merged))
}

// Message 取出按编码创建的报错的编码和参数；不是按编码创建的报错返回 false。
func Message(err error) (i18n.Message, bool) {
	if err == nil {
		return i18n.Message{}, false
	}
	code := gerror.Code(err)
	key := code.Message()
	if key == "" || !i18n.Has(key) {
		return i18n.Message{}, false
	}
	params, _ := code.Detail().(i18n.Params)
	return i18n.Message{Key: key, Params: params}, true
}
