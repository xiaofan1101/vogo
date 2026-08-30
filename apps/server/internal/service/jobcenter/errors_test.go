package jobcenter

import (
	"errors"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	jobmodel "vogo/internal/model/jobcenter"
)

func TestExpectedJobCenterClientErrorsCarrySafeCodes(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code int
	}{
		{name: "public credential", err: validateAgentRequest(jobmodel.AgentIdentity{}, "", ""), code: consts.CodeInvalidToken},
		{name: "public lease conflict", err: businessError("任务租约已失效"), code: jobCenterBusinessErrorCode},
		{name: "management state conflict", err: businessError("运行环境不存在"), code: jobCenterBusinessErrorCode},
		{name: "invalid cursor", err: func() error { _, err := decodeLogCursor("!"); return err }(), code: consts.CodeParamInvalid},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.err == nil || gerror.Code(test.err).Code() != test.code {
				t.Fatalf("error code = %d, want %d, err=%v", gerror.Code(test.err).Code(), test.code, test.err)
			}
		})
	}
}

func TestBusinessSentinelKeepsErrorsIsSemantics(t *testing.T) {
	cause := errors.New("unavailable")
	err := businessErrorWrap(cause, "任务不可用")
	if !errors.Is(err, cause) || gerror.Code(err).Code() != jobCenterBusinessErrorCode {
		t.Fatalf("coded sentinel lost identity or business code: %v", err)
	}
}

func TestInternalJobCenterFailureDoesNotCarryClientSafeCode(t *testing.T) {
	err := internalError("Webhook 请求失败")
	if code := gerror.Code(err).Code(); code == consts.CodeDbError || code == consts.CodeParamInvalid || code == jobCenterBusinessErrorCode {
		t.Fatalf("internal failure unexpectedly carries client-safe code %d: %v", code, err)
	}
}
