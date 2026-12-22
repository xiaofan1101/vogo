package jobcenter

import (
	"context"
	"errors"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	jobmodel "vogo/internal/model/jobcenter"
)

func TestExpectedJobCenterClientErrorsCarrySafeCodes(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code int
	}{
		{name: "public credential", err: validateAgentRequest(jobmodel.AgentIdentity{}, "", ""), code: consts.CodeInvalidToken},
		{name: "public lease conflict", err: businessError("job.lease_invalid"), code: jobCenterBusinessErrorCode},
		{name: "management state conflict", err: businessError("job.environment_unavailable"), code: jobCenterBusinessErrorCode},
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
	err := businessErrorWrap(cause, "job.job_unavailable")
	if !errors.Is(err, cause) || gerror.Code(err).Code() != jobCenterBusinessErrorCode {
		t.Fatalf("coded sentinel lost identity or business code: %v", err)
	}
}

// 包裹了原因的业务报错同样带编码和参数：返回给调用方时按请求语言渲染，且不暴露原因的文字。
func TestWrappedBusinessErrorRendersInRequestLanguage(t *testing.T) {
	err := businessErrorWrap(errJobQuotaExceeded, "job.execution_shard_limit", i18n.Params{"max": maxJobShardCount})
	if !isJobQuotaExceeded(err) {
		t.Fatalf("wrapped quota error lost its sentinel: %v", err)
	}
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	reason, message, ok := inputerror.ClientText(english, err)
	if !ok || reason != "job.execution_shard_limit" || message != "A single execution cannot have more than 1000 shards." {
		t.Fatalf("ClientText = %q %q %v", reason, message, ok)
	}
	if _, message, _ = inputerror.ClientText(context.Background(), err); message != "单次执行的分片数不能超过 1000" {
		t.Fatalf("default language message = %q", message)
	}
}

func TestInternalJobCenterFailureDoesNotCarryClientSafeCode(t *testing.T) {
	err := internalError("notification.webhook_request_failed")
	if code := gerror.Code(err).Code(); code == consts.CodeDbError || code == consts.CodeParamInvalid || code == jobCenterBusinessErrorCode {
		t.Fatalf("internal failure unexpectedly carries client-safe code %d: %v", code, err)
	}
}
