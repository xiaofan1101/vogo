package jobcenter

import (
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

const jobCenterBusinessErrorCode = 30005

func inputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func inputErrorf(format string, args ...any) error {
	return gerror.NewCodef(gcode.New(consts.CodeParamInvalid, "", nil), format, args...)
}

func permissionError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), message)
}

func credentialError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeInvalidToken, "", nil), message)
}

func credentialErrorf(format string, args ...any) error {
	return gerror.NewCodef(gcode.New(consts.CodeInvalidToken, "", nil), format, args...)
}

func businessError(message string) error {
	return gerror.NewCode(gcode.New(jobCenterBusinessErrorCode, "", nil), message)
}

func businessErrorf(format string, args ...any) error {
	return gerror.NewCodef(gcode.New(jobCenterBusinessErrorCode, "", nil), format, args...)
}

func businessErrorWrap(cause error, message string) error {
	return gerror.WrapCode(gcode.New(jobCenterBusinessErrorCode, "", nil), cause, message)
}

func internalError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), message)
}
