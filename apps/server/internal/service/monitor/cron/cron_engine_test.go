package cron

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
)

func TestValidateCronTaskRejectsInvalidScheduleAndUnknownHandler(t *testing.T) {
	engine := &sCronEngine{registry: make(map[string]CronFunc)}
	engine.Register("known", func(context.Context) error { return nil })
	// 这两类都是使用者能改正的输入问题，要返回明确提示，不能变成“系统内部错误”。
	for _, attempt := range []struct{ target, expression string }{{"known", "not-a-cron"}, {"known", "0 0 0 30 2 *"}, {"unknown", "0 * * * * *"}} {
		err := engine.ValidateTask(context.Background(), attempt.target, attempt.expression)
		if !inputerror.IsClientError(err) {
			t.Fatalf("%+v must be rejected with a client message, got %v", attempt, err)
		}
	}
	if err := engine.ValidateTask(context.Background(), "known", "0 * * * * *"); err != nil {
		t.Fatal(err)
	}
}

func TestValidateCronInvocationScopeBlocksTenantFromPlatformHandlers(t *testing.T) {
	if err := validateCronInvocationScope("default", "cleanExpiredLogs"); err != nil {
		t.Fatal(err)
	}
	if err := validateCronInvocationScope("tenant_a", "customTenantJob"); err != nil {
		t.Fatal(err)
	}
	for name := range builtInCronFuncs() {
		if !isGlobalCronFunc(name) {
			t.Fatalf("built-in scope missing: %s", name)
		}
		if err := validateCronInvocationScope("tenant_a", name); err == nil {
			t.Fatalf("tenant can execute platform handler: %s", name)
		}
	}
}

func TestCronHandlerPanicBecomesRedactableError(t *testing.T) {
	const secret = "cron-panic-secret"
	err := runCronHandlerWithLease(context.Background(), func(context.Context) error {
		panic(fmt.Sprintf("password=%s", secret))
	}, time.Hour, func(context.Context) error { return nil })
	if err == nil {
		t.Fatal("handler panic was discarded")
	}
	diagnostic := safelog.DiagnosticError(err)
	if strings.Contains(diagnostic, secret) || !strings.Contains(diagnostic, "[REDACTED]") {
		t.Fatalf("panic secret exposed: %s", diagnostic)
	}
}

// 定时清理不信任存着的保留天数：低于配置下限的值（例如从备份恢复回来的旧配置）按下限算，日志不会因此提前被删。
func TestRetentionDaysNeverGoBelowTheConfiguredMinimum(t *testing.T) {
	for _, tc := range []struct {
		key          string
		stored, want int
	}{
		{"audit.operLog.retentionDays", 1, 180},
		{"audit.loginLog.retentionDays", 30, 180},
		{"audit.memberLoginLog.retentionDays", 0, 180},
		{"audit.operLog.retentionDays", 400, 400},
		{"audit.cronLog.retentionDays", 1, 180},
		{"audit.smsSendLog.retentionDays", 1, 180},
	} {
		if got := retentionDays(tc.key, tc.stored, 180); got != tc.want {
			t.Errorf("retentionDays(%s, %d) = %d, want %d", tc.key, tc.stored, got, tc.want)
		}
	}
}
