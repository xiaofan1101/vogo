package middleware

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"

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
		"framework internal": gerror.NewCode(gcode.CodeInternalError, `SELECT * FROM agent_node WHERE secret_hash='secret'`),
	} {
		t.Run(name, func(t *testing.T) {
			code, message, status, internal := taskCenterErrorResponse("/api/v1/job/v1/trigger", err)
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

func TestAgentManagerErrorsUseTaskCenterSafetyBoundary(t *testing.T) {
	err := errors.New(`pq: invalid input syntax containing private_key_ciphertext`)
	code, message, status, matched := taskCenterErrorResponse("/api/v1/admin/agent-manager/certificate-authorities/save", err)
	if !matched || code != consts.CodeError || status != http.StatusInternalServerError || message != taskCenterInternalErrorMessage {
		t.Fatalf("Agent Manager internal error was not hidden: code=%d message=%q status=%d matched=%v", code, message, status, matched)
	}
}

func TestTaskCenterServerLogKeepsOriginalCauseAfterRedaction(t *testing.T) {
	err := gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), "AWS KMS AccessDeniedException requestId=req-123 password=must-not-enter-log secret_hash='hash-secret' SQLSTATE 23505")
	if got := taskCenterInternalLogCode(err); got != consts.CodeDbError {
		t.Fatalf("internal log code = %d, want %d", got, consts.CodeDbError)
	}
	detail := taskCenterLogDetail(err)
	for _, expected := range []string{"AWS KMS AccessDeniedException", "requestId=req-123", "SQLSTATE 23505"} {
		if !strings.Contains(detail, expected) {
			t.Fatalf("server diagnostic log lost %q: %s", expected, detail)
		}
	}
	for _, secret := range []string{"must-not-enter-log", "hash-secret"} {
		if strings.Contains(detail, secret) {
			t.Fatalf("server diagnostic log leaked %q: %s", secret, detail)
		}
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
			path: "/api/v1/job/v1/trigger", err: gerror.NewCode(gcode.New(consts.CodeInvalidToken, "", nil), "任务触发凭证无效"),
			wantCode: consts.CodeInvalidToken, wantStatus: http.StatusUnauthorized, wantText: "任务触发凭证无效",
		},
		{
			path: "/api/v1/job/v1/trigger", err: gerror.NewCode(gcode.CodeValidationFailed, "请求幂等键不能为空"),
			wantCode: gcode.CodeValidationFailed.Code(), wantStatus: http.StatusBadRequest, wantText: "请求幂等键不能为空",
		},
	} {
		code, message, status, matched := taskCenterErrorResponse(testCase.path, testCase.err)
		if code != testCase.wantCode || message != testCase.wantText || status != testCase.wantStatus || !matched {
			t.Fatalf("unexpected response: code=%d message=%q status=%d matched=%v", code, message, status, matched)
		}
	}
}

func TestTaskCenterWrappedInputErrorLogsCauseWithoutReturningIt(t *testing.T) {
	cause := errors.New("json decoder failed near secret_hash='must-not-log'")
	err := gerror.WrapCode(gcode.New(consts.CodeParamInvalid, "", nil), cause, "消息格式无效")
	_, message, status, matched := taskCenterErrorResponse("/api/v1/admin/agent-manager/configurations/save", err)
	if !matched || status != http.StatusBadRequest || message != "消息格式无效" {
		t.Fatalf("wrapped client error response changed: matched=%v status=%d message=%q", matched, status, message)
	}
	detail := taskCenterLogDetail(err)
	if !strings.Contains(detail, "json decoder failed") || strings.Contains(detail, "must-not-log") {
		t.Fatalf("wrapped diagnostic cause was lost or leaked: %s", detail)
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
		_, got, status, matched := taskCenterErrorResponse("/api/v1/job/v1/trigger", err)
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
		t.Assert(shouldSkipResponseBody(http.StatusNotModified, 0, 0, ""), true)
		t.Assert(shouldSkipResponseBody(http.StatusNoContent, 0, 0, ""), true)
		t.Assert(shouldSkipResponseBody(http.StatusOK, 0, 0, ""), false)
		t.Assert(shouldSkipResponseBody(http.StatusOK, 10, 0, ""), true)
		t.Assert(shouldSkipResponseBody(http.StatusOK, 0, 10, ""), true)
		t.Assert(shouldSkipResponseBody(http.StatusOK, 0, 0, "text/event-stream; charset=utf-8"), true)
	})
}

func TestResponseHandlerDoesNotAppendJSONAfterExecutionLogStreamFlush(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.BindMiddleware("/*", ResponseHandler)
	server.BindHandler("/api/v1/admin/job-center/executions/logs/stream", func(r *ghttp.Request) {
		r.Response.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		r.Response.Write("event: snapshot\ndata: {}\n\n")
		r.Response.Flush()
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/v1/admin/job-center/executions/logs/stream", server.GetListenedPort()))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(body), "event: snapshot\ndata: {}\n\n"; got != want {
		t.Fatalf("stream response=%q, want exactly %q", got, want)
	}
}
