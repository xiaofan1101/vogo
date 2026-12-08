package jobcenter

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

const jobCenterBusinessErrorCode = 30005

// 下面的报错辅助函数里 key 是翻译表里的编码（job.*），params 是文案参数；返回给调用方时按请求语言渲染。

func inputError(key string, params ...i18n.Params) error {
	return inputerror.New(consts.CodeParamInvalid, key, params...)
}

func permissionError(key string, params ...i18n.Params) error {
	return inputerror.New(consts.CodeNoPermission, key, params...)
}

func credentialError(key string, params ...i18n.Params) error {
	return inputerror.New(consts.CodeInvalidToken, key, params...)
}

func businessError(key string, params ...i18n.Params) error {
	return inputerror.New(jobCenterBusinessErrorCode, key, params...)
}

// businessErrorWrap 与 businessError 相同，但保留 cause，供调用方用 errors.Is 区分原因。
func businessErrorWrap(cause error, key string, params ...i18n.Params) error {
	merged := i18n.Merge(params...)
	return gerror.WrapCode(gcode.New(jobCenterBusinessErrorCode, key, merged), cause, i18n.Text(i18n.Default, key, merged))
}

// internalError 创建不返回给调用方的报错（接口统一返回内部错误）。告警投递失败等会经 safelog.PublicMessage 写进表，
// 读出时按查看人的语言渲染，所以 key 也是翻译表里的编码。
func internalError(key string, params ...i18n.Params) error {
	return inputerror.Internal(key, params...)
}
