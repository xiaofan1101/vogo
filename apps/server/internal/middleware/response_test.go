package middleware

import (
	"context"
	"encoding/json"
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
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// internalErrorMessage 是默认语言下内部错误给调用方的通用提示。
var internalErrorMessage = i18n.Text(i18n.ZhCN, internalErrorKey, nil)

// 按编码创建的报错按请求语言返回提示，并带上编码；内部错误的通用提示也按请求语言返回。
func TestErrorResponsesFollowTheRequestLanguage(t *testing.T) {
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	code, reason, message, status := secureErrorResponse(english, inputerror.Invalid(inputerror.RequestFailedKey))
	if code != consts.CodeParamInvalid || reason != inputerror.RequestFailedKey || status != http.StatusBadRequest ||
		message != i18n.Text(i18n.EnUS, inputerror.RequestFailedKey, nil) {
		t.Fatalf("keyed error: code=%d reason=%q message=%q status=%d", code, reason, message, status)
	}
	_, reason, message, _ = secureErrorResponse(english, errors.New("pq: secret"))
	if reason != internalErrorKey || message != i18n.Text(i18n.EnUS, internalErrorKey, nil) {
		t.Fatalf("internal error: reason=%q message=%q", reason, message)
	}
}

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

func TestGlobalInternalErrorsUseGenericClientMessage(t *testing.T) {
	for name, err := range map[string]error{
		"uncoded sql":        errors.New(`pq: duplicate key value violates unique constraint "uk_job_definition_code" (SQLSTATE 23505)`),
		"coded database":     gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), `password=super-secret host=database.internal`),
		"framework internal": gerror.NewCode(gcode.CodeInternalError, `SELECT * FROM agent_node WHERE secret_hash='secret'`),
	} {
		t.Run(name, func(t *testing.T) {
			code, _, message, status := secureErrorResponse(context.Background(), err)
			if code != consts.CodeError || message != internalErrorMessage || status != http.StatusInternalServerError {
				t.Fatalf("unexpected response: code=%d message=%q status=%d", code, message, status)
			}
			for _, forbidden := range []string{"pq:", "SQLSTATE", "secret", "constraint", "SELECT"} {
				if strings.Contains(message, forbidden) {
					t.Fatalf("client message leaks %q: %q", forbidden, message)
				}
			}
		})
	}
}

func TestAgentManagerErrorsUseGlobalSafetyBoundary(t *testing.T) {
	err := errors.New(`pq: invalid input syntax containing private_key_ciphertext`)
	code, _, message, status := secureErrorResponse(context.Background(), err)
	if code != consts.CodeError || status != http.StatusInternalServerError || message != internalErrorMessage {
		t.Fatalf("Agent Manager internal error was not hidden: code=%d message=%q status=%d", code, message, status)
	}
}

func TestServerLogKeepsOriginalCauseAfterRedaction(t *testing.T) {
	err := gerror.NewCode(gcode.New(consts.CodeDbError, "", nil), "AWS KMS AccessDeniedException requestId=req-123 password=must-not-enter-log secret_hash='hash-secret' SQLSTATE 23505")
	if got := internalErrorLogCode(err); got != consts.CodeDbError {
		t.Fatalf("internal log code = %d, want %d", got, consts.CodeDbError)
	}
	detail := internalErrorLogDetail(err)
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
	if got := internalErrorLogCode(errors.New("secret raw database error")); got != gcode.CodeNil.Code() {
		t.Fatalf("uncoded internal error log code = %d, want framework nil code", got)
	}
}

func TestCodedBusinessAndValidationErrorsStayVisible(t *testing.T) {
	for _, testCase := range []struct {
		err        error
		wantCode   int
		wantStatus int
		wantText   string
	}{
		{
			err:      gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "任务参数无效"),
			wantCode: consts.CodeParamInvalid, wantStatus: http.StatusBadRequest, wantText: "任务参数无效",
		},
		{
			err:      gerror.NewCode(gcode.New(consts.CodeInvalidToken, "", nil), "任务触发凭证无效"),
			wantCode: consts.CodeInvalidToken, wantStatus: http.StatusUnauthorized, wantText: "任务触发凭证无效",
		},
		{
			err:      gerror.NewCode(gcode.CodeValidationFailed, "请求幂等键不能为空"),
			wantCode: gcode.CodeValidationFailed.Code(), wantStatus: http.StatusBadRequest, wantText: "请求幂等键不能为空",
		},
		{
			err:      gerror.NewCode(gcode.CodeServerBusy, "服务暂不可用"),
			wantCode: gcode.CodeServerBusy.Code(), wantStatus: http.StatusServiceUnavailable, wantText: "服务暂不可用",
		},
	} {
		code, _, message, status := secureErrorResponse(context.Background(), testCase.err)
		if code != testCase.wantCode || message != testCase.wantText || status != testCase.wantStatus {
			t.Fatalf("unexpected response: code=%d message=%q status=%d", code, message, status)
		}
	}
}

func TestWrappedInputErrorLogsCauseWithoutReturningIt(t *testing.T) {
	cause := errors.New("json decoder failed near secret_hash='must-not-log'")
	err := gerror.WrapCode(gcode.New(consts.CodeParamInvalid, "", nil), cause, "消息格式无效")
	_, _, message, status := secureErrorResponse(context.Background(), err)
	if status != http.StatusBadRequest || message != "消息格式无效" {
		t.Fatalf("wrapped client error response changed: status=%d message=%q", status, message)
	}
	detail := internalErrorLogDetail(err)
	if !strings.Contains(detail, "json decoder failed") || strings.Contains(detail, "must-not-log") {
		t.Fatalf("wrapped diagnostic cause was lost or leaked: %s", detail)
	}
}

func TestInternalCodeIsNotTrustedAsClientSafe(t *testing.T) {
	for _, code := range []int{
		gcode.CodeDbOperationError.Code(), gcode.CodeInternalError.Code(), gcode.CodeInternalPanic.Code(),
		consts.CodeDbError, consts.CodeRedisError,
	} {
		err := gerror.NewCode(gcode.New(code, "", nil), "password=secret SQLSTATE 23505")
		gotCode, _, message, status := secureErrorResponse(context.Background(), err)
		if gotCode != consts.CodeError || status != http.StatusInternalServerError || message != internalErrorMessage {
			t.Fatalf("internal code %d leaked: code=%d message=%q status=%d", code, gotCode, message, status)
		}
	}
}

func TestCodedClientErrorCannotInjectLogsOrUnboundedResponse(t *testing.T) {
	for _, message := range []string{"bad\r\nX-Fake: injected", strings.Repeat("x", 513), "\x00secret"} {
		err := gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
		_, _, got, status := secureErrorResponse(context.Background(), err)
		if got != "请求处理失败" || status != http.StatusBadRequest {
			t.Fatalf("unsafe coded message was returned: %q", got)
		}
	}
}

func TestGlobalErrorPolicyHidesInternalErrorsOnEveryRoute(t *testing.T) {
	for _, path := range []string{
		"/api/v1/admin/user/list",
		"/api/v1/admin/platform/agent-manager/gateway-certificate/update",
		"/api/v1/admin/agent-manager/configurations/create",
	} {
		code, _, message, status := secureErrorResponse(context.Background(), errors.New("database password=secret SQLSTATE 23505"))
		if code != consts.CodeError || message != internalErrorMessage || status != http.StatusInternalServerError {
			t.Fatalf("internal error leaked on %s: code=%d message=%q status=%d", path, code, message, status)
		}
	}
}

func TestGlobalErrorPolicyKeepsCodedClientErrorsVisible(t *testing.T) {
	err := gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "参数无效")
	code, _, message, status := secureErrorResponse(context.Background(), err)
	if code != consts.CodeParamInvalid || message != "参数无效" || status != http.StatusBadRequest {
		t.Fatalf("safe business error changed: code=%d message=%q status=%d", code, message, status)
	}
}

func TestStepUpResponseKeepsReasonAndHidesConfiguration(t *testing.T) {
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.ZhCN)})
	for _, tc := range []struct {
		code   int
		reason string
	}{
		{consts.CodeStepUpRequired, "auth.step_up_required"},
		{consts.CodeStepUpMfaRequired, "auth.step_up_mfa_not_enabled"},
		{consts.CodeStepUpMfaRequired, "auth.mfa_unavailable"},
	} {
		code, reason, message, status := secureErrorResponse(ctx, inputerror.New(tc.code, tc.reason))
		if status != http.StatusForbidden || code != tc.code || reason != tc.reason ||
			message == "" || message == reason || strings.Contains(message, "主密钥") {
			t.Fatalf("step-up response: HTTP %d, code=%d, reason=%q, message=%q", status, code, reason, message)
		}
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

// 需要先绑定二次验证的账号访问其他接口时返回专用错误码，前端据此转到绑定页；HTTP 状态与无权限相同。
func TestMfaSetupRequiredIsForbiddenWithItsOwnCode(t *testing.T) {
	err := mfaSetupRequiredError()
	if gerror.Code(err).Code() != consts.CodeMfaSetupRequired {
		t.Fatalf("mfa setup error code = %d", gerror.Code(err).Code())
	}
	if status := clientErrorHTTPStatus(consts.CodeMfaSetupRequired); status != http.StatusForbidden {
		t.Fatalf("mfa setup required status = %d", status)
	}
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

func TestResponseHandlerReplacesBufferedInternalError(t *testing.T) {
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
	server.BindHandler("/buffered-error", func(r *ghttp.Request) {
		r.Response.Header().Set("Content-Disposition", `attachment; filename="secret.txt"`)
		r.Response.Write("SQLSTATE 23505 password=must-not-leak")
		r.SetError(errors.New("database password=must-not-leak"))
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/buffered-error", server.GetListenedPort()))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status=%d, want %d", response.StatusCode, http.StatusInternalServerError)
	}
	if disposition := response.Header.Get("Content-Disposition"); disposition != "" {
		t.Fatalf("content disposition was retained: %q", disposition)
	}
	if got := string(body); strings.Contains(got, "must-not-leak") || !strings.Contains(got, internalErrorMessage) {
		t.Fatalf("buffered internal error response=%q", got)
	}
}

// 接口返回的内置数据编码（如内置角色名）按请求语言换成译文，用户填写的名称原样返回。
func TestResponseLocalizesSeedKeys(t *testing.T) {
	type role struct {
		Name string `json:"name"`
	}
	data := []role{{Name: "role.seed.superadmin"}, {Name: "财务"}}
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	raw, err := json.Marshal(localizeSeedData(english, data))
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"name":"` + i18n.Text(i18n.EnUS, "role.seed.superadmin", nil) + `"},{"name":"财务"}]`
	if string(raw) != want {
		t.Fatalf("english = %s, want %s", raw, want)
	}
	if raw, _ := json.Marshal(localizeSeedData(context.Background(), data)); string(raw) != `[{"name":"超级管理员"},{"name":"财务"}]` {
		t.Fatalf("chinese = %s", raw)
	}
	if localizeSeedData(english, nil) != nil {
		t.Fatal("nil data must stay nil")
	}
}
