package inputerror

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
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

// Internal 创建不返回给调用方的报错（接口统一返回内部错误），用于后台任务、定时任务把失败原因写进表：
// 写入前经 safelog.PublicMessage 转成编码和参数，读出时按查看人的语言渲染。
func Internal(key string, params ...i18n.Params) error {
	return newSkip(gcode.CodeInternalError.Code(), key, params)
}

// Wrap 用编码包住一个底层报错，同 Internal 不返回给调用方。底层报错放在参数 error 里，
// 写进表时由 safelog.PublicMessage 转换（数据库错误换成通用提示，其余去掉敏感内容）；errors.Is/As 仍能找到底层报错。
func Wrap(err error, key string, params ...i18n.Params) error {
	if err == nil {
		return nil
	}
	merged := i18n.Merge(append(params, i18n.Params{"error": err})...)
	return gerror.WrapCodeSkip(gcode.New(gcode.CodeInternalError.Code(), key, merged), 1, err, i18n.Text(i18n.Default, key, merged))
}
