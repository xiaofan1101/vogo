package middleware

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/consts"
)

func TestUnhandledHttpStatusUsesErrorResponse(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		code, message, ok := responseForUnhandledHttpStatus(http.StatusNotFound)
		t.Assert(ok, true)
		t.Assert(code, consts.CodeError)
		t.Assert(message, "Not Found")

		_, _, ok = responseForUnhandledHttpStatus(http.StatusOK)
		t.Assert(ok, false)
	})
}

func TestTaskCenterInternalErrorsUseGenericClientMessage(t *testing.T) {
	for name, err := range map[string]error{
		"uncoded sql":        errors.New(`pq: duplicate key value violates unique constraint "uk_job_definition_code" (SQLSTATE 23505)`),
		"coded database":     gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), `password=super-secret host=database.internal`),
		"framework internal": gerror.NewCode(gcode.CodeInternalError, `SELECT * FROM job_agent WHERE token_hash='secret'`),
	} {
		t.Run(name, func(t *testing.T) {
			code, message, status, internal := taskCenterErrorResponse("/api/v1/job/v1/agent/register", err)
			if code != consts.CodeError || message != taskCenterInternalErrorMessage || status != http.StatusInternalServerError || !internal {
				t.Fatalf("unexpected response: code=%d message=%q status=%d internal=%v", code, message, status, internal)
			}
			for _, forbidden := range []string{"pq:", "SQLSTATE", "secret", "constraint", "SELECT"} {
				if strings.Contains(message, forbidden) {
					t.Fatalf("client message leaks %q: %q", forbidden, message)
				}
			}
		})
	}
}

func TestTaskCenterInternalLogUsesCodeWithoutFormattingSensitiveError(t *testing.T) {
	err := gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), "password=must-not-enter-log SQLSTATE 23505")
	if got := taskCenterInternalLogCode(err); got != consts.CodeDbError {
		t.Fatalf("internal log code = %d, want %d", got, consts.CodeDbError)
	}
	if got := taskCenterInternalLogCode(errors.New("secret raw database error")); got != gcode.CodeNil.Code() {
		t.Fatalf("uncoded internal error log code = %d, want framework nil code", got)
	}
}

func TestTaskCenterCodedBusinessAndValidationErrorsStayVisible(t *testing.T) {
	for _, testCase := range []struct {
		path       string
		err        error
		wantCode   int
		wantStatus int
		wantText   string
	}{
		{
			path: "/api/v1/admin/job-center/jobs/save", err: gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "任务参数无效"),
			wantCode: consts.CodeParamInvalid, wantStatus: http.StatusBadRequest, wantText: "任务参数无效",
		},
		{
			path: "/api/v1/job/v1/agent/register", err: gerror.NewCode(gcode.New(consts.CodeInvalidToken, "", nil), "Agent 凭证无效"),
			wantCode: consts.CodeInvalidToken, wantStatus: http.StatusUnauthorized, wantText: "Agent 凭证无效",
		},
		{
			path: "/api/v1/job/v1/agent/start", err: gerror.NewCode(gcode.CodeValidationFailed, "Agent ID 不能为空"),
			wantCode: gcode.CodeValidationFailed.Code(), wantStatus: http.StatusBadRequest, wantText: "Agent ID 不能为空",
		},
	} {
		code, message, status, matched := taskCenterErrorResponse(testCase.path, testCase.err)
		if code != testCase.wantCode || message != testCase.wantText || status != testCase.wantStatus || !matched {
			t.Fatalf("unexpected response: code=%d message=%q status=%d matched=%v", code, message, status, matched)
		}
	}
}

func TestTaskCenterInternalCodeIsNotTrustedAsClientSafe(t *testing.T) {
	for _, code := range []int{
		gcode.CodeDbOperationError.Code(), gcode.CodeInternalError.Code(), gcode.CodeInternalPanic.Code(),
		consts.CodeDbError, consts.CodeRedisError,
	} {
		err := gerror.NewCode(gcode.New(code, "", nil), "password=secret SQLSTATE 23505")
		gotCode, message, status, matched := taskCenterErrorResponse("/api/v1/admin/job-center/jobs", err)
		if !matched || gotCode != consts.CodeError || status != http.StatusInternalServerError || message != taskCenterInternalErrorMessage {
			t.Fatalf("internal code %d leaked: code=%d message=%q status=%d matched=%v", code, gotCode, message, status, matched)
		}
	}
}

func TestTaskCenterCodedClientErrorCannotInjectLogsOrUnboundedResponse(t *testing.T) {
	for _, message := range []string{"bad\r\nX-Fake: injected", strings.Repeat("x", 513), "\x00secret"} {
		err := gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
		_, got, status, matched := taskCenterErrorResponse("/api/v1/job/v1/agent/start", err)
		if !matched || got != "请求处理失败" || status != http.StatusBadRequest {
			t.Fatalf("unsafe coded message was returned: %q", got)
		}
	}
}

func TestTaskCenterErrorPolicyDoesNotChangeOtherRoutes(t *testing.T) {
	if _, _, _, matched := taskCenterErrorResponse("/api/v1/admin/user/list", errors.New("database secret")); matched {
		t.Fatal("task-center policy changed an unrelated route")
	}
}

func TestHttpStatusForBusinessErrorCode(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(httpStatusForErrorCode(consts.CodePasswordWrong), http.StatusBadRequest)
		t.Assert(httpStatusForErrorCode(consts.CodeUserNotFound), http.StatusBadRequest)
		t.Assert(httpStatusForErrorCode(consts.CodeNoPermission), http.StatusForbidden)
		t.Assert(httpStatusForErrorCode(consts.CodeDbError), http.StatusInternalServerError)
	})
}

func TestResponseHandlerSkipsExplicitNoBodyStatuses(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(shouldSkipResponseBody(http.StatusNotModified, 0), true)
		t.Assert(shouldSkipResponseBody(http.StatusNoContent, 0), true)
		t.Assert(shouldSkipResponseBody(http.StatusOK, 0), false)
		t.Assert(shouldSkipResponseBody(http.StatusOK, 10), true)
	})
}
